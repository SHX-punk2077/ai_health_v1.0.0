"""中文 / 中英数字混合分词与统一预处理（jieba）。

查询与文档必须走**完全相同**的规则，否则 BM25 的词表与查询词对不上。
本模块是唯一的入口：任何地方都不要直接调用 jieba.cut。

三条硬约束（Step 3B 任务书）：
1. 固定分词器版本（jieba 版本号 + 词表指纹写进 manifest 与 bm25.index，加载时校验）；
2. 保留否定词（不 / 不能 / 不建议 / 避免 ...）——停用词过滤绝不能把它们删掉，
   否则「不建议剧烈运动」会退化成「剧烈运动」，检索语义反转；
3. 不过度删停用词：只删纯标点与极少量虚词，宁多留勿错删。

预处理版本、分词器版本、词表指纹三者任一变化都意味着旧索引不可用
（加载时拒绝，而不是静默用新规则去查旧词表）。
"""

from __future__ import annotations

import hashlib
import logging
import re
import unicodedata

import jieba

logger = logging.getLogger(__name__)

TOKENIZER_NAME = "jieba"
# 预处理规则版本：NFKC 归一化 + 小写 + 去纯标点 + 保留否定词 + 极简停用词。
# 改动本文件的分词/过滤逻辑时必须同时递增此版本号，旧索引会因此被判为不兼容。
PREPROCESS_VERSION = "v1"

# 否定词：即便出现在停用词表里也必须保留（这里显式独立成表，二者取并集前先判否定词）。
NEGATION_TOKENS = frozenset(
    {
        "不",
        "不能",
        "不是",
        "不会",
        "不要",
        "不建议",
        "不宜",
        "不可以",
        "避免",
        "没有",
        "无",
        "未",
        "别",
        "禁止",
        "非",
        "否",
        "否认",
        "禁忌",
        "禁用",
    }
)

# 极简停用词：只处理高频虚词与疑问语气词，医学名词、动词、形容词一律不删。
STOPWORDS = frozenset(
    {
        "的",
        "了",
        "是",
        "在",
        "和",
        "与",
        "或",
        "也",
        "就",
        "都",
        "而",
        "及",
        "等",
        "着",
        "之",
        "其",
        "这",
        "那",
        "吗",
        "呢",
        "吧",
        "啊",
        "呀",
        "么",
        "过",
    }
)

# 领域词表：只加「多字医学名词 + 多字否定短语」，让文档与查询切出同一个词；
# 单字仍会被切出来，不影响单字命中。改动本表会改变 lexiconVersion 指纹，
# 已构建的索引会因此被判为不兼容（必须重建），见 tokenizer_info()。
MEDICAL_TERMS = (
    # 多字否定短语：保证「不建议 / 不能 / 不要 / 避免」不会被拆开或删掉
    "不建议",
    "不能",
    "不会",
    "不要",
    "不可以",
    "不宜",
    "避免",
    "禁止",
    "禁忌",
    "没有",
    "无明显",
    # 血压与心血管
    "高血压",
    "低血压",
    "收缩压",
    "舒张压",
    "血压",
    "动脉粥样硬化",
    "冠心病",
    "心梗",
    "脑卒中",
    "胸痛",
    "心悸",
    # 血糖与代谢
    "空腹血糖",
    "餐后血糖",
    "糖化血红蛋白",
    "低血糖",
    "高血糖",
    "糖尿病",
    "胰岛素",
    "血脂",
    "胆固醇",
    "低密度脂蛋白",
    "高密度脂蛋白",
    "甘油三酯",
    "尿酸",
    "体重指数",
    # 运动
    "运动强度",
    "有氧运动",
    "无氧运动",
    "剧烈运动",
    "中等强度",
    "高强度",
    "心率",
    "最大心率",
    "热身",
    "拉伸",
    # 生活方式
    "低盐饮食",
    "隐形盐",
    "膳食纤维",
    "戒烟",
    "限酒",
    "睡眠",
    "BMI",
    "HbA1c",
    "DASH",
)

# 纯标点 / 纯符号（\W 在 re.UNICODE 下不会匹配汉字，因此汉字永远保留）
_PUNCTUATION_RE = re.compile(r"^[\W_]+$", re.UNICODE)
_WHITESPACE_RE = re.compile(r"\s+")


def _register_lexicon() -> str:
    """把领域词表注册进 jieba，并返回词表指纹（改动词表即指纹变化）。"""
    for term in sorted(MEDICAL_TERMS, key=lambda item: (len(item), item)):
        jieba.add_word(term)
    digest = hashlib.sha256("\n".join(sorted(MEDICAL_TERMS)).encode("utf-8")).hexdigest()
    return digest[:16]


LEXICON_VERSION = _register_lexicon()


def tokenizer_info() -> dict[str, str]:
    """写进 manifest 与 bm25.index 的分词器指纹，加载索引时逐字段比对。"""
    return {
        "name": TOKENIZER_NAME,
        "version": f"{TOKENIZER_NAME}-{jieba.__version__}",
        "preprocessVersion": PREPROCESS_VERSION,
        "lexiconVersion": LEXICON_VERSION,
    }


def tokenize(text: str) -> list[str]:
    """把一段中英数字混合文本切成 BM25 词项；空文本返回空列表。"""
    normalized = normalize(text)
    if not normalized:
        return []
    tokens: list[str] = []
    for raw in jieba.cut(normalized, cut_all=False):
        token = raw.strip()
        if not token:
            continue
        if _PUNCTUATION_RE.match(token):
            continue
        if token in NEGATION_TOKENS:
            tokens.append(token)
            continue
        if token in STOPWORDS:
            continue
        tokens.append(token)
    return tokens


def normalize(text: str) -> str:
    """全角转半角（NFKC）、转小写、压缩空白；不做任何截断。"""
    if text is None:
        return ""
    unified = unicodedata.normalize("NFKC", str(text)).lower()
    return _WHITESPACE_RE.sub(" ", unified).strip()
