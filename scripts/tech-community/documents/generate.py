"""根据原始证据重建前五册 Markdown，保留直接编写的第六册，再统一校验。"""

from architecture import architecture
from deployment import deployment
from dialogue import dialogue
from interview import interview
from product import product
from verify import main as verify


def generate():
    for creator in (product, architecture, deployment, interview, dialogue):
        creator()
    verify()


if __name__ == "__main__":
    generate()
