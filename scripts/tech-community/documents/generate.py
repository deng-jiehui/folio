"""重建由 API 逐题记录生成的第五册，保留直接维护的 Markdown，统一复核六册。"""

from dialogue import dialogue
from verify import main as verify


def generate():
    dialogue()
    verify()


if __name__ == "__main__":
    generate()
