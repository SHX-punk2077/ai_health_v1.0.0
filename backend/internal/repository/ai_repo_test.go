package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"gorm.io/gorm"

	"ai_health/internal/model/entity"
	"ai_health/internal/repository"
)

func TestAIRepoConversationOwnership(t *testing.T) {
	db := openTestDB(t)
	resetTables(t, db)
	ctx := context.Background()

	alice := mustUser(t, db, "alice_ai")
	bob := mustUser(t, db, "bob_ai")

	repo := repository.NewAIRepo(db)
	conv := &entity.AIConversation{UserID: alice.ID, Title: "减脂计划", Status: 1}
	if err := repo.CreateConversation(ctx, conv); err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	got, err := repo.GetConversation(ctx, alice.ID, conv.ID)
	if err != nil || got == nil {
		t.Fatalf("本人应能读取会话: %v", err)
	}
	other, err := repo.GetConversation(ctx, bob.ID, conv.ID)
	if err != nil {
		t.Fatalf("越权读取不应报错，只应查不到: %v", err)
	}
	if other != nil {
		t.Fatal("越权读取必须返回 nil")
	}

	if n, err := repo.CloseConversation(ctx, bob.ID, conv.ID, 2); err != nil || n != 0 {
		t.Fatalf("他人不应能关闭会话: rows=%d err=%v", n, err)
	}
	if n, err := repo.DeleteConversation(ctx, bob.ID, conv.ID); err != nil || n != 0 {
		t.Fatalf("他人不应能删除会话: rows=%d err=%v", n, err)
	}
	if n, err := repo.CloseConversation(ctx, alice.ID, conv.ID, 2); err != nil || n != 1 {
		t.Fatalf("本人关闭应成功: rows=%d err=%v", n, err)
	}
}

func TestAIRepoListConversationsIsolated(t *testing.T) {
	db := openTestDB(t)
	resetTables(t, db)
	ctx := context.Background()

	alice := mustUser(t, db, "alice_list")
	bob := mustUser(t, db, "bob_list")
	repo := repository.NewAIRepo(db)

	for i := 0; i < 3; i++ {
		if err := repo.CreateConversation(ctx, &entity.AIConversation{UserID: alice.ID, Title: "a", Status: 1}); err != nil {
			t.Fatalf("创建会话失败: %v", err)
		}
	}
	if err := repo.CreateConversation(ctx, &entity.AIConversation{UserID: bob.ID, Title: "b", Status: 1}); err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	list, total, err := repo.ListConversations(ctx, alice.ID, 0, 10)
	if err != nil {
		t.Fatalf("ListConversations: %v", err)
	}
	if total != 3 || len(list) != 3 {
		t.Fatalf("只能看到自己的 3 个会话，实际 total=%d len=%d", total, len(list))
	}
}

// AppendTurn 必须把一轮问答的两条消息写在同一个事务里：
// 任一消息失败都要整体回滚（不留孤儿用户消息，也不留空会话）。
func TestAIRepoAppendTurnAtomic(t *testing.T) {
	db := openTestDB(t)
	resetTables(t, db)
	ctx := context.Background()

	u := mustUser(t, db, "turn_user")
	repo := repository.NewAIRepo(db)

	// 正常路径：新会话 + 两条消息一次写入，序号连续。
	conv := &entity.AIConversation{UserID: u.ID, Title: "事务", Status: 1}
	user := &entity.AIMessage{MessageRole: entity.RoleUser, Content: "q1"}
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: "a1"}
	if err := repo.AppendTurn(ctx, conv, user, assistant, true); err != nil {
		t.Fatalf("正常写入失败: %v", err)
	}
	if conv.ID == 0 || user.SequenceNo != 1 || assistant.SequenceNo != 2 {
		t.Fatalf("会话/序号错误: conv=%d user=%d assistant=%d", conv.ID, user.SequenceNo, assistant.SequenceNo)
	}
	msgs, total, err := repo.ListMessages(ctx, conv.ID, nil, 0, 10)
	if err != nil || total != 2 || len(msgs) != 2 {
		t.Fatalf("应写入两条消息: total=%d err=%v", total, err)
	}
	if msgs[0].MessageRole != entity.RoleUser || msgs[1].MessageRole != entity.RoleAssistant {
		t.Fatalf("消息角色顺序错误: %+v", msgs)
	}

	// 注入助手消息写入失败：新会话与用户消息都必须回滚。
	failAssistant := true
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_assistant_turn", func(tx *gorm.DB) {
		if m, ok := tx.Statement.Dest.(*entity.AIMessage); ok && failAssistant && m.MessageRole == entity.RoleAssistant {
			tx.AddError(errors.New("injected assistant insert failure"))
		}
	}); err != nil {
		t.Fatalf("注册回调失败: %v", err)
	}

	badConv := &entity.AIConversation{UserID: u.ID, Title: "失败会话", Status: 1}
	badUser := &entity.AIMessage{MessageRole: entity.RoleUser, Content: "q2"}
	badAssistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: "a2"}
	if err := repo.AppendTurn(ctx, badConv, badUser, badAssistant, true); err == nil {
		t.Fatal("助手消息写入失败时 AppendTurn 应返回错误")
	}
	convs, convTotal, err := repo.ListConversations(ctx, u.ID, 0, 10)
	if err != nil || convTotal != 1 || len(convs) != 1 || convs[0].ID != conv.ID {
		t.Fatalf("失败的新会话不应落库: total=%d err=%v", convTotal, err)
	}
	if _, total, _ := repo.ListMessages(ctx, conv.ID, nil, 0, 10); total != 2 {
		t.Fatalf("失败事务不应写入用户消息: 现有消息 %d", total)
	}

	// 已有会话内失败：用户消息也必须回滚，序号不能前进。
	badUser2 := &entity.AIMessage{MessageRole: entity.RoleUser, Content: "q3"}
	badAssistant2 := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: "a3"}
	if err := repo.AppendTurn(ctx, conv, badUser2, badAssistant2, false); err == nil {
		t.Fatal("已有会话内助手写入失败也应返回错误")
	}
	msgs, total, err = repo.ListMessages(ctx, conv.ID, nil, 0, 10)
	if err != nil || total != 2 || len(msgs) != 2 {
		t.Fatalf("失败事务不应追加消息: total=%d err=%v", total, err)
	}
	if msgs[1].SequenceNo != 2 {
		t.Fatalf("失败事务不应推进序号: %d", msgs[1].SequenceNo)
	}

	// 关闭失败注入后，同一会话可继续正常写入。
	failAssistant = false
	user3 := &entity.AIMessage{MessageRole: entity.RoleUser, Content: "q4"}
	assistant3 := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: "a4"}
	if err := repo.AppendTurn(ctx, conv, user3, assistant3, false); err != nil {
		t.Fatalf("恢复后写入失败: %v", err)
	}
	if user3.SequenceNo != 3 || assistant3.SequenceNo != 4 {
		t.Fatalf("恢复后序号错误: user=%d assistant=%d", user3.SequenceNo, assistant3.SequenceNo)
	}
}

// sequence_no 必须在并发下连续且不重复：AppendMessage 用会话行锁串行化 MAX+1。
func TestAIRepoAppendMessageConcurrentSequence(t *testing.T) {
	db := openTestDB(t)
	resetTables(t, db)
	ctx := context.Background()

	u := mustUser(t, db, "seq_user")
	repo := repository.NewAIRepo(db)
	conv := &entity.AIConversation{UserID: u.ID, Title: "并发", Status: 1}
	if err := repo.CreateConversation(ctx, conv); err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			m := &entity.AIMessage{ConversationID: conv.ID, MessageRole: entity.RoleUser, Content: "hi"}
			if err := repo.AppendMessage(ctx, m); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发写入失败: %v", err)
	}

	msgs, total, err := repo.ListMessages(ctx, conv.ID, nil, 0, 50)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if total != n || len(msgs) != n {
		t.Fatalf("消息数应为 %d，实际 total=%d len=%d", n, total, len(msgs))
	}
	for i, m := range msgs {
		if m.SequenceNo != uint32(i+1) {
			t.Fatalf("序号应为 1..%d 连续，实际第 %d 条为 %d", n, i, m.SequenceNo)
		}
	}
}
