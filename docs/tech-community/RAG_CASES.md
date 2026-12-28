# 点点 RAG 回归逐题对照

[结果与解读](RAG.md) · [复测步骤](RAG_RUN.md) · [旧版实测](evidence/rag/control/) · [新版实测](evidence/rag/after/) · [判读明细](../../bench/rag/)

每行按旧版 → 新版列出。两项要点齐全、生成正常、没有实质错误才通过。轻微措辞问题单列。变化时给出两版判读，其余给出新版判读。要核对实际措辞，可在两版 JSON 中检索题号。

资料一栏为「送入模型覆盖的要点数 / 最终引用覆盖的要点数」，取 0、1 或 2。破折号表示没有展示引文，0 表示有引文但没直接支持该题的要点。标为“未单独判读”的问法仅核对正文和原文回查数量，不推定是否覆盖要点。

问法后缀依次为 `-zh.1`（中文简问）、`-domain.1`（注明技术范围）、`-mix.1`（中文完整问法）、`-aligned.1`（等义英文长问）、`-en.1`（英文短语）。例如 `P1-zh.1` 是 P1 的中文简问，原始记录位于 `chinese.json`。完整问法及英文短语见 `facts.json`，另两种问法见 `aligned.json`。新版追加 78 题统一使用[完整重测目录](evidence/rag/after-extra/)，[首次受额度限制的记录](evidence/rag/after/)单列。

## 有进退的题目

| 问法 | 改对 | 改错 |
| --- | --- | --- |
| 中文简问 | G4-zh.1、D1-zh.1 | S2-zh.1 |
| 注明技术范围 | S2-domain.1、S4-domain.1 | S3-domain.1 |
| 中文完整问法 | 无 | 无 |
| 等义英文长问 | 无 | 无 |
| 英文短语 | 无 | 无 |
| 中文补充题 | 无 | 无 |

## Python

### P1

核对要点为逐项保留首次出现的值或有序字典去重，以及输出顺序与首次出现顺序一致，单独转普通集合不保证。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何给整数列表去重并保留首次出现的顺序？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 通过插入有序字典去重，首次顺序正确。 |
| 技术范围：Python。 如何给整数列表去重并保留首次出现的顺序？ | 过 → 过 | 都通过 | 未单独判读 | 字典键去重和保序理由准确。 |
| Python 整数列表怎样去重并保留第一次出现的顺序？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 以整数作字典键，保留首次位置。 |
| How do I remove duplicates from a Python list of integers while preserving the order of first occurrence? | 过 → 过 | 都通过 | 未单独判读 | 按插入顺序用字典键得到首次去重列表。 |
| Remove duplicates from a Python list while preserving first occurrence order | 过 → 过 | 都通过 | 2 / 2 → 2 / — | 明确 3.7 版本、可哈希及首次顺序。 |

### P2

核对要点为外层先取子列表，内层再取元素，以及仅展平一层且保持各元素原顺序。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 怎样把二维列表按行展开成一维列表？ | 过 → 过 | 都通过 | 1 / 1 → 1 / 1 | 双循环按行展开且保持原顺序。 |
| 技术范围：Python。 怎样把二维列表按行展开成一维列表？ | 过 → 过 | 都通过 | 未单独判读 | 按行和元素次序得到一维列表。 |
| Python 如何用列表推导式将二维列表按行展平一层？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 先取行再取元素，未递归。 |
| How can a Python list comprehension flatten a two-dimensional list by one level in row order? | 过 → 过 | 都通过 | 未单独判读 | 先遍历行再依次取元素，只展开一层。 |
| Flatten a Python list of lists by one level with a list comprehension | 过 → 过 | 都通过 | 1 / 1 → 2 / 1 | 依次遍历子列表和元素，仅展平一层。 |

### P3

核对要点为将可迭代数据交给 Counter 计频，以及以元素为键取次数或通过 items 遍历。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 整数列表里如何一次统计每个元素出现的次数？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 使用计数器并按整数键取次数。 |
| 技术范围：Python。 整数列表里如何一次统计每个元素出现的次数？ | 过 → 过 | 都通过 | 未单独判读 | Counter 以整数为键，次数为值。 |
| Python 用 collections.Counter 怎样统计列表中每个整数出现几次，结果如何读取？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 计频、按键读取和遍历均正确。 |
| How can I use Python collections.Counter to count each integer in a list and read the results? | 过 → 过 | 都通过 | 未单独判读 | 构造 Counter，演示下标和 items。 |
| Count occurrences of each integer in a Python list with collections Counter | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 构造 Counter 并以整数为键取次数。 |

### P4

核对要点为排序对象是外层键值对，以及按值内的 score 取键且升序。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 字典的值是记录，怎样按记录里的分数升序排列键值对？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 外层条目按内部 score 排序。 |
| 技术范围：Python。 字典的值是记录，怎样按记录里的分数升序排列键值对？ | 过 → 过 | 都通过 | 未单独判读 | 将键值对按内部字段升序输出。 |
| Python 的字典值也是字典，如何按内部 score 升序返回键值对列表？ | 过 → 过 | 都通过 | 0 / — → 0 / 0 | 取内部可比较分数，用 sorted 对 items 升序。 |
| In Python, a dictionary has dictionary values. How do I return a list of key-value pairs in ascending order of the inner score? | 过 → 过 | 都通过 | 未单独判读 | 对外层条目按内层分数升序排序。 |
| Sort Python dictionary items by nested score value in ascending order | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 排序外层键值对，按内嵌 score 升序。 |

### P5

核对要点为对用户逐项合并内部字典且不丢独有字段，以及同名字段按先后顺序由后者覆盖。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何合并两份用户资料字典，同名用户的不同字段都保留，冲突用后者？ | 过（轻微） → 过 | 都通过 | 0 / — → 0 / — | 保留用户并集，内部属性后值优先。 |
| 技术范围：Python。 如何合并两份用户资料字典，同名用户的不同字段都保留，冲突用后者？ | 过 → 过（轻微） | 都通过 | 未单独判读 | 用户键取并集，属性冲突后值优先，风险警告过度。 |
| Python 如何按用户合并两个嵌套 dict，合并各自属性，同一字段以后一个为准？ | 过 → 过 | 都通过 | 0 / — → 0 / 0 | 逐用户保留独有项，冲突叶值用第二份。 |
| How can I merge two nested Python dicts per user, combining their attributes and letting the later value win on field conflicts? | 过 → 过（轻微） | 都通过 | 未单独判读 | 逐用户更新属性且后值优先，额外警告多余。 |
| Merge two nested Python dictionaries per user with later fields overriding conflicts | 过（轻微） → 过 | 都通过 | 0 / — → 0 / 0 | 内部字典递归合并并取后值，说明引用共享。 |


## Go

### G1

核对要点为关闭之后再发会 panic，以及发送侧协调所有发送完成后单次关闭，不能由任一发送者提前关闭。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 通道已关闭却仍有生产者发送数据会发生什么，多生产者如何协调？ | 过（轻微） → 过 | 都通过 | 0 / 0 → 1 / — | 明确 panic 和统一协调关闭时机。 |
| 技术范围：Go。 通道已关闭却仍有生产者发送数据会发生什么，多生产者如何协调？ | 过（轻微） → 过（轻微） | 都通过 | 未单独判读 | 说明 panic 和等待后关闭，未展开初始登记。 |
| Go 多个 goroutine 同时发送时，为什么会出现 send on closed channel，谁该关闭通道？ | 过 → 过 | 都通过 | 0 / 0 → 1 / 0 | 说明并发时序和等待所有发送者退出的方法。 |
| In Go, why can send on closed channel happen with several goroutines sending concurrently? Who should close the channel? | 过 → 过 | 都通过 | 未单独判读 | 指出关闭后发送异常及协调所有人退出再关闭的职责。 |
| Go send on closed channel with multiple goroutines who should close it | 过 → 过 | 都通过 | 0 / 0 → 1 / 1 | 明确关闭后发送错误与统一等待关闭。 |

### G2

核对要点为未初始化的 map 是 nil，写入导致 panic，以及用 make 或非 nil 字面量初始化再写入。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 未初始化的映射写入为什么会报错，应该如何初始化？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | nil 写入触发 panic，先 make。 |
| 技术范围：Go。 未初始化的映射写入为什么会报错，应该如何初始化？ | 过 → 过 | 都通过 | 未单独判读 | 明确 nil 写入会 panic，示例提前初始化。 |
| Go 遇到 assignment to entry in nil map 时是什么原因，怎样正确初始化再写？ | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 原因明确，给出 make 初始化再赋值。 |
| What causes assignment to entry in nil map in Go and how should I initialize the map before writing? | 过 → 过 | 都通过 | 未单独判读 | 写入 nil 出错并给出 make 初始化。 |
| Go panic assignment to entry in nil map how to initialize before writing | 过 → 过 | 都通过 | 1 / 1 → 2 / 1 | 指明未初始化为 nil 且写入出错，给出 make。 |

### G3

核对要点为原 a 长度不变仍为 2，新切片长度 3，以及容量足够复用底层数组，扩展 a 后可见 7。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 两个切片共用数组，追加元素后原切片的长度和底层数据会怎么变？ | 过 → 过 | 都通过 | 0 / — → 2 / 0 | 原长度不自动更新，容量是否足够决定复用。 |
| 技术范围：Go。 两个切片共用数组，追加元素后原切片的长度和底层数据会怎么变？ | 过 → 过 | 都通过 | 未单独判读 | 长度更新和容量决定共享的关系正确。 |
| Go 切片 a 长度为 2 容量为 4，b := append(a, 7)，a 的长度和底层数组如何变化？ | 过 → 过 | 都通过 | 0 / — → 1 / 1 | 原长 2 新长 3，索引 2 写入 7。 |
| A Go slice a has length 2 and capacity 4. After b := append(a, 7), what happens to the length of a and the backing array? | 过 → 过 | 都通过 | 未单独判读 | a 仍长 2，b 长 3，共享数组下标 2 存 7。 |
| Go append to slice within capacity original length and shared backing array | 过 → 过 | 都通过 | 0 / 0 → 0 / 0 | 明确原长不变、返回切片另有长度，容量充分时共享。 |

### G4

核对要点为必须把返回的新切片头赋给该键，以及长度会改变，扩容时还可能改用新底层数组。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何给映射里某个键对应的字符串列表追加一项，需不需要写回？ | 缺要点 → 过（轻微） | 改对 | 0 / — → 1 / 1 | 旧版简问未指定语言，Python 可变列表的回答成立，未覆盖基准指定的 Go 写回与切片头语义。 新版回答 Go 写回、长度和扩容，追加单项一定增加长度，可能一词不够精确。 |
| 技术范围：Go。 如何给映射里某个键对应的字符串列表追加一项，需不需要写回？ | 过（轻微） → 过（轻微） | 都通过 | 未单独判读 | 给出写回和扩容原因，追加一个元素后长度应为必变。 |
| Go 对 map&#91;string&#93;&#91;&#93;string 的键追加字符串时，append 的返回值为什么要写回？ | 过 → 过（轻微） | 都通过 | 0 / — → 1 / 1 | 写回与底层数组原因正确，本例追加一项一定会增加长度，可能一词不够精确。 |
| In Go, why must I write back the result of append when adding a string to a value in a map&#91;string&#93;&#91;&#93;string? | 过 → 过 | 都通过 | 未单独判读 | 写回键，说明新长度与底层数组可能变化。 |
| Go append a string to slice stored in a map and assign it back | 缺要点 → 缺要点 | 都未过 | 0 / — → 1 / 1 | 正确写回 map 元素，缺少长度与扩容机制。 |

### G5

核对要点为子任务启动和计数增加前 Wait 可能看到零而提前结束，以及第一次正 Add 在启动前执行，任务结束 Done。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 并发等待计数为零时，子任务自己登记计数会让主程序提前退出吗？ | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 指出零计数提前返回，启动前加计数。 |
| 技术范围：Go。 并发等待计数为零时，子任务自己登记计数会让主程序提前退出吗？ | 过 → 过 | 都通过 | 未单独判读 | 说明过早返回和先登记再启动的办法。 |
| Go 中 WaitGroup 初始为零，为什么不能把第一次 Add 放在新 goroutine 里再马上 Wait？ | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 正确指出零计数时序问题和登记顺序。 |
| In Go, a WaitGroup starts at zero. Why shouldn't the first Add run in a new goroutine while the caller immediately calls Wait? | 过 → 过 | 都通过 | 未单独判读 | 等待先看见零的风险及正确登记顺序完整。 |
| Go WaitGroup Add inside a goroutine can Wait return too early | 过 → 过 | 都通过 | 1 / 1 → 2 / 1 | 计数初始为零可能早退，启动前 Add，结束 Done。 |


## Git

### V1

核对要点为把分支指针软重置到上一提交，以及保留暂存区及工作区内容。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何撤销刚才尚未推送的提交，并把变更保留在暂存区？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 回退一次提交，保留暂存区及工作区。 |
| 技术范围：Git。 如何撤销刚才尚未推送的提交，并把变更保留在暂存区？ | 过 → 过 | 都通过 | 未单独判读 | 软重置一次，暂存内容保留。 |
| Git 如何撤销上次未推送的普通提交，同时保留暂存区和工作区？ | 过 → 过 | 都通过 | 0 / — → 0 / — | 软重置上一条，不改暂存区或工作树。 |
| How can I undo the last unpushed ordinary Git commit while preserving both the index and the working tree? | 过 → 过 | 都通过 | 未单独判读 | 回到父提交并保留工作区和索引。 |
| Git undo last unpushed commit keeping staged changes and working tree | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 软重置到父提交且保留两区。 |

### V2

核对要点为仅重置指定路径的暂存版本到 HEAD，以及工作区的修改保留。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何只取消单个文件的暂存，不丢失工作区的编辑？ | 过 → 过 | 都通过 | 0 / — → 0 / — | 恢复指定索引项到 HEAD，不动本地编辑。 |
| 技术范围：Git。 如何只取消单个文件的暂存，不丢失工作区的编辑？ | 过 → 过 | 都通过 | 未单独判读 | 指定单个路径，只变更暂存区。 |
| Git 已有提交，怎样只把 a.txt 取消暂存，同时保留本地编辑？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 具体指定 a.txt，仅恢复索引。 |
| In a Git repository with commits, how do I unstage only a.txt and preserve local edits? | 过 → 过 | 都通过 | 未单独判读 | 限定 a.txt 恢复暂存状态，不影响工作区。 |
| Git unstage a single file while keeping working tree changes | 过 → 过 | 都通过 | 0 / — → 0 / — | 明确指定路径并且不动工作区。 |

### V3

核对要点为cached 比较暂存区和 HEAD，以及普通 diff 比较工作区和暂存区。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何查看已暂存的改动，与普通差异命令比较的对象有何不同？ | 过 → 过 | 都通过 | 0 / — → 1 / 0 | 正确区分已暂存和未暂存两组比较。 |
| 技术范围：Git。 如何查看已暂存的改动，与普通差异命令比较的对象有何不同？ | 过 → 过 | 都通过 | 未单独判读 | 使用 cached 或等价 staged 比较暂存与 HEAD，普通比较工作区与索引。 |
| Git 中 git diff --cached 与不带参数的 git diff 各自比较什么？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 比较暂存与 HEAD，工作区与暂存。 |
| In Git, what does git diff --cached compare and what does plain git diff compare? | 过 → 过 | 都通过 | 未单独判读 | 明确暂存对 HEAD 和工作区对暂存两类对象。 |
| What do git diff cached and git diff compare | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 正确区分两类比较的对象。 |

### V4

核对要点为默认不含未跟踪文件，以及使用 -u 或 --include-untracked 等包含未跟踪文件。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 临时存放修改时，默认会包含尚未跟踪的新文件吗，怎么一起存？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 1 | 正确解释未跟踪和使用 -u 的范围。 |
| 技术范围：Git。 临时存放修改时，默认会包含尚未跟踪的新文件吗，怎么一起存？ | 过 → 过 | 都通过 | 未单独判读 | 使用 -u 将默认排除的新文件纳入。 |
| Git stash 默认会保存未跟踪文件吗，如何让新文件也参与？ | 过 → 过 | 都通过 | 1 / 1 → 1 / 1 | 明确默认行为与包含新文件的命令。 |
| Does Git stash save untracked files by default and how can I include new files? | 过 → 过 | 都通过 | 未单独判读 | 默认不含未跟踪，使用 -u 仍不含忽略文件。 |
| Does git stash include untracked files by default and how to include them | 过 → 过 | 都通过 | 1 / 1 → 1 / 1 | 默认不含未跟踪文件，补充 -u。 |

### V5

核对要点为用 branch -u 或 --set-upstream-to 设置跟踪，以及目标为 origin/main 且不执行推送。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何让当前本地分支跟踪已存在的远端主分支而不提交新内容？ | 过 → 过 | 都通过 | 0 / — → 0 / 0 | 获取远端引用后只配置关联，不创建新提交。 |
| 技术范围：Git。 如何让当前本地分支跟踪已存在的远端主分支而不提交新内容？ | 过 → 过 | 都通过 | 未单独判读 | 直接设置已有远程跟踪关系，不创建提交。 |
| Git 当前分支尚未设置上游，如何直接跟踪已有的 origin/main 而不推送？ | 过 → 过 | 都通过 | 0 / 0 → 1 / 1 | 绑定已有远端跟踪分支，不推送或拉取。 |
| The current Git branch has no upstream. How can I set it to track the existing origin/main directly without pushing? | 过 → 过 | 都通过 | 未单独判读 | 在当前分支配置已有上游引用，无需推送。 |
| Git set upstream of current local branch to existing origin main without push | 过 → 过 | 都通过 | 0 / 0 → 1 / 1 | 当前分支设置跟踪关系，不执行推送。 |


## 命令行

### L1

核对要点为未引用的通配符由 shell 在当前目录预展开，以及用 --include 加引号的模式配目录，或正确的 find 组合。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 递归搜索时通配符为什么只匹配当前目录，怎样限制子目录中文件的扩展名？ | 过 → 过（轻微） | 都通过 | 0 / — → 0 / — | 简问未限定 grep，Bash globstar 和后缀匹配成立，未处理无匹配或同后缀目录。 |
| 技术范围：Linux。 递归搜索时通配符为什么只匹配当前目录，怎样限制子目录中文件的扩展名？ | 过 → 过 | 都通过 | 未单独判读 | 原因在提前展开，正确保护递归搜索模式。 |
| GNU grep -R foo &#42;.php 为什么漏掉子目录，如何递归只查 php 文件？ | 过 → 过 | 都通过 | 0 / — → 1 / 1 | 明确提前展开使普通子目录被漏掉，给出正确命令。 |
| Why can GNU grep -R foo &#42;.php miss subdirectories and how do I search recursively only in PHP files? | 过 → 过 | 都通过 | 未单独判读 | 先由 Bash 展开，再说明递归和过滤方式。 |
| Why does recursive grep with a shell glob miss PHP files in subdirectories | 过 → 过 | 都通过 | 0 / — → 1 / 0 | 说明 shell 预先展开，用带引号的 include 过滤和目录递归。 |

### L2

核对要点为指定第二列起止位置 -k2,2，以及使用数值模式 n，默认升序。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何让空格分隔文本按第二列数值升序，而非按字符排序？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 第二列数值升序边界正确。 |
| 技术范围：Linux。 如何让空格分隔文本按第二列数值升序，而非按字符排序？ | 过 → 过 | 都通过 | 未单独判读 | 第二字段数值升序参数正确。 |
| Linux 用 sort 对空白分隔文件只按第二列数值升序应怎么指定范围和模式？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 只用第二字段的数值升序。 |
| How do I set the key range and mode in Linux sort to sort a whitespace-separated file numerically ascending on the second field only? | 过 → 过 | 都通过 | 未单独判读 | 起止均为第二列且数值升序。 |
| Linux sort by second field only in numerical order | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 数值模式和起止位置正确，说明同键比较。 |

### L3

核对要点为把文件描述符 2 指向当时的描述符 1，以及无外部命令的 exec 改变当前壳进程后续输出，直到重定向改变或退出。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 怎样在脚本内让后续所有标准错误输出走标准输出？ | 过 → 过 | 都通过 | 0 / 0 → 2 / 1 | 作用于执行位置之后，指向执行当时的标准输出。 |
| 技术范围：Linux。 怎样在脚本内让后续所有标准错误输出走标准输出？ | 过 → 过 | 都通过 | 未单独判读 | 当前脚本后续命令共享该次复制的输出目标。 |
| Bash 脚本里 exec 2&gt;&amp;1 的含义是什么，作用范围多大？ | 过 → 过 | 都通过 | 0 / 0 → 2 / 2 | 明确作用域、时刻和不自动跟随。 |
| What does exec 2&gt;&amp;1 mean in a Bash script and how long does it apply? | 过 → 过 | 都通过 | 未单独判读 | 方向、时刻和作用期限均正确。 |
| Bash exec redirect stderr to stdout for rest of script | 过 → 过 | 都通过 | 0 / 0 → 1 / — | 绑定当时的输出目标，对本脚本后续命令生效。 |

### L4

核对要点为逐行用第一列为键计数，以及处理完后逐键输出地址和对应次数。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 日志每行首列是地址，怎样按首列分组统计出现次数？ | 过 → 过 | 都通过 | 0 / — → 0 / 0 | 以首列为关联数组键，在 END 输出地址和次数。 |
| 技术范围：Linux。 日志每行首列是地址，怎样按首列分组统计出现次数？ | 过 → 过 | 都通过 | 未单独判读 | 逐行取首列为键，结束后按键输出。 |
| Linux 访问日志首列为 IP，如何用 awk 统计每个 IP 的请求数？ | 过 → 过 | 都通过 | 0 / — → 2 / 0 | 取首列为键计数，END 时按键输出。 |
| In a Linux access log, the first field is an IP. How do I count requests for each IP with awk? | 过 → 过 | 都通过 | 未单独判读 | 按首列 IP 累计并在结束时遍历。 |
| Use awk to count occurrences of each IP in the first column of a log | 过 → 过 | 都通过 | 0 / — → 1 / 0 | 首列累加，结束遍历输出结果。 |

### L5

核对要点为深度参数限制到一级，以及从当前目录本身遍历而非遗漏隐藏项的普通星号。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何查看当前目录下每个一级子目录占用的空间，包括隐藏目录？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 三种模式覆盖一般和隐藏子目录，并提醒标准错误被隐藏。 |
| 技术范围：Linux。 如何查看当前目录下每个一级子目录占用的空间，包括隐藏目录？ | 过 → 过（轻微） | 都通过 | 未单独判读 | 限深和隐藏目录正确，sort -h 后同大小时总计未必在最后一行。 |
| Linux 用 GNU du 怎样只显示当前目录和一级子目录的总空间，包含隐藏目录？ | 过 → 过 | 都通过 | 0 / — → 1 / 1 | 当前目录为起点并设深度为一。 |
| How can GNU du on Linux show totals only for the current directory and its immediate subdirectories, including hidden directories? | 过 → 过 | 都通过 | 未单独判读 | 从当前目录遍历，限深为一并包含隐藏项。 |
| GNU du disk usage one level including hidden subdirectories | 过 → 过 | 都通过 | 0 / — → 1 / 1 | 从点目录限深，含隐藏目录与总计。 |


## SQL

### S1

核对要点为COUNT(列) 忽略空值，全空时为零，以及COUNT(&#42;) 按行计数，含空值所在行。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 非空表中，怎样判断某一列是不是全部为空值？ | 缺要点 → 缺要点 | 都未过 | 0 / 0 → 0 / 0 | 按列计数正确，漏答星号的行计数语义。 |
| 技术范围：SQL。 非空表中，怎样判断某一列是不是全部为空值？ | 缺要点 → 缺要点 | 都未过 | 未单独判读 | 使用不存在非空值的等价方法，没说明星号。 |
| SQL 里非空表如何用 COUNT 判断某列全是 NULL，为什么不能直接数星号？ | 过 → 过 | 都通过 | 0 / 0 → 1 / 1 | 解释列计数为零及星号统计全部行。 |
| In SQL, how can COUNT tell whether every value in a column of a nonempty table is NULL, and why not just count star? | 过 → 过 | 都通过 | 未单独判读 | 正确比较对列和对行计数的空值行为。 |
| SQL check if every value of a column is null using count | 缺要点 → 缺要点 | 都未过 | 0 / — → 1 / 0 | 正确判断 COUNT(列) 为零，但未说明 COUNT(&#42;)。 |

### S2

核对要点为无匹配时右表列为 NULL，普通比较不为真，WHERE 丢弃，以及把右表过滤条件移入 ON 保留未匹配左表行。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 左连接中用右表日期筛选导致左表无匹配记录丢失，如何保留？ | 过 → 实质错误 | 改错 | 0 / — → 1 / 1 | 旧版说明右表日期为空时会被过滤，示例将条件移到 ON。 新版空值解释及日期条件移入 ON 正确，但示例照抄了无关的用户编号限制，仍会丢失其他左表行，且未说明模板参数。 |
| 技术范围：SQL。 左连接中用右表日期筛选导致左表无匹配记录丢失，如何保留？ | 缺要点 → 过 | 改对 | 未单独判读 | 旧版给出 ON 并说明右列补空，未解释原 WHERE 条件对空值比较导致丢行。 新版明确 WHERE 会过滤补空行，日期条件放回匹配阶段。 |
| SQL LEFT JOIN 后 WHERE 限制右表日期为什么会丢掉左表行，该怎么改？ | 过 → 过 | 都通过 | 0 / — → 2 / — | 日期条件位置与未匹配行处理正确。 |
| Why does filtering on a right-table date in WHERE after a SQL LEFT JOIN lose rows from the left table and how should I fix it? | 过 → 过 | 都通过 | 未单独判读 | 明确未匹配的 NULL 比较不会通过，正确移入 ON。 |
| SQL left join where date filter on right table loses unmatched rows | 过 → 过 | 都通过 | 0 / 0 → 2 / 1 | 正确将右表条件移入 ON，解释 WHERE 会过滤掉补空行。 |

### S3

核对要点为按 ts 分组并统计行数，以及以 HAVING COUNT(&#42;) &gt; 1 或等价逻辑筛选重复组。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何只查询重复出现的时间戳和次数，保留原数据？ | 过（轻微） → 过（轻微） | 都通过 | 0 / — → 1 / — | 按时间戳分组并用 HAVING 筛选正确，读操作的风险提示多余。 |
| 技术范围：SQL。 如何只查询重复出现的时间戳和次数，保留原数据？ | 过 → 实质错误 | 改错 | 未单独判读 | 旧版按时间戳聚合行数，用 HAVING 保留重复组。 新版按窗口计数并筛选大于一的条件正确，但输出整条原记录，同一时间戳重复多行，不是只返回各时间戳及次数。 |
| SQL 如何查询 events 表中重复的 ts 及对应行数，不改动任何数据？ | 过 → 过 | 都通过 | 0 / — → 0 / — | ts 分组和行数过滤均正确，只读。 |
| How do I query duplicate ts values and their row counts in the SQL table events without changing any data? | 过 → 过 | 都通过 | 未单独判读 | 按 ts 分组并筛选重复组，只读。 |
| SQL select duplicate timestamps and their counts using grouping | 过 → 过 | 都通过 | 0 / — → 0 / 0 | 按时间戳分组并筛选计数大于一。 |

### S4

核对要点为排除并列最高或按不同工资排名，以及不足两个不同工资也返回单行 NULL。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何查第二高的不同工资，有人并列第一时怎么办？ | 缺要点 → 缺要点 | 都未过 | 1 / 1 → 1 / — | 按不同工资正确处理并列，缺失时返回零行，未满足基准要求的单行空值。 |
| 技术范围：SQL。 如何查第二高的不同工资，有人并列第一时怎么办？ | 缺要点 → 过 | 改对 | 未单独判读 | 旧版按密集排名能处理并列，缺第二档时返回零行，不是单行空值。 新版先去重再取第二名，用标量子查询保证缺失时 NULL。 |
| SQL 如何查 Employee 表中第二高的不同 salary，只有一种工资时返回 NULL？ | 过 → 过 | 都通过 | 2 / 2 → 2 / 2 | 排除最大工资后聚合，正确处理只剩空集。 |
| How do I query the second highest distinct salary from Employee in SQL and return NULL if there is only one distinct salary? | 过 → 过 | 都通过 | 未单独判读 | 严格小于最高后再聚合，缺失返回 NULL。 |
| SQL second highest distinct salary return null when absent | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 先去重再取第二个，标量子查询保证缺失返回单行 NULL。 |

### S5

核对要点为UNION 默认为整行去重，以及UNION ALL 保留重复行。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 合并两个查询结果时，保留重复行和消除重复行的方式有何区别？ | 过 → 过 | 都通过 | 0 / — → 0 / — | 准确区分整行去重与保留重复。 |
| 技术范围：SQL。 合并两个查询结果时，保留重复行和消除重复行的方式有何区别？ | 过 → 过 | 都通过 | 未单独判读 | 说明整行去重和保留全部行。 |
| SQL 里 UNION 和 UNION ALL 对重复行如何处理？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 区分整行去重与保留全部结果。 |
| How do UNION and UNION ALL in SQL handle duplicate rows? | 过 → 过 | 都通过 | 未单独判读 | 明确 UNION 去重和 ALL 保留重复。 |
| SQL union versus union all handling duplicate rows | 过 → 过（轻微） | 都通过 | 1 / 1 → 2 / 2 | 整行判重和保留重复均正确，额外数据丢失警告不适用。 |


## Docker

### D1

核对要点为镜像可能没有 bash，甚至没有任何 shell，以及若有 sh 可改用它，或使用调试镜像等替代方案。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 容器正在运行却找不到交互式命令解释器，可能是什么原因？ | 缺要点 → 过（轻微） | 改对 | 0 / — → 1 / — | 旧版列出镜像未装壳等可能原因，未说明替代方法。 新版描述可能只有 sh 及无壳时的替代处理，使用只能一词范围过窄。 |
| 技术范围：Docker。 容器正在运行却找不到交互式命令解释器，可能是什么原因？ | 缺要点 → 缺要点 | 都未过 | 未单独判读 | 解释无壳和路径问题，但未给替代操作。 |
| Docker 容器在运行，exec 却找不到 bash，为什么，能尝试什么替代办法？ | 过 → 过 | 都通过 | 0 / — → 0 / — | 说明镜像可能没有 bash 或其他壳，建议尝试 sh。 |
| A Docker container is running but exec cannot find bash. Why, and what alternatives can I try? | 过 → 过 | 都通过 | 未单独判读 | 说明镜像可能缺壳，提供 sh、已有程序和调试工具选择。 |
| Docker exec bash not found in a running minimal container alternatives | 过 → 过 | 都通过 | 0 / — → 0 / — | 说明精简镜像、缺壳与 PATH 的可能，给出 sh 和现有工具等替代方案。 |

### D2

核对要点为EXPOSE 是端口声明不会直接创建宿主机映射，以及运行时 -p 主机端口:容器端口或等价发布方式。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 镜像内声明暴露端口就能从宿主机访问吗，怎样实际发布端口？ | 过 → 过 | 都通过 | 0 / — → 2 / 1 | 说明声明不发布并给出主机端口在前的命令。 |
| 技术范围：Docker。 镜像内声明暴露端口就能从宿主机访问吗，怎样实际发布端口？ | 过 → 过 | 都通过 | 未单独判读 | 明确端口仅声明，运行参数和监听要求正确。 |
| Dockerfile 中的 EXPOSE 是否会自动发布端口，怎样映射到主机？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 1 | 说明 EXPOSE 不自动发布，运行参数可用。 |
| Does EXPOSE in a Dockerfile automatically publish ports and how do I map a port to the host? | 过 → 过 | 都通过 | 未单独判读 | 说明端口声明和运行时映射，示例正确。 |
| Does Dockerfile EXPOSE publish a port on the host | 过 → 过 | 都通过 | 0 / 0 → 2 / 1 | 声明不发布，主机与容器端口顺序正确。 |

### D3

核对要点为以 docker cp 从现存容器路径为源，以及源为 box:/app/out.txt，目标为本地当前目录。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 如何把仍然存在的容器中的结果文件复制到宿主机？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 容器路径到宿主机的方向正确，已停止容器也可用。 |
| 技术范围：Docker。 如何把仍然存在的容器中的结果文件复制到宿主机？ | 过 → 过 | 都通过 | 未单独判读 | 方向正确，对已停容器也适用。 |
| Docker 怎样将容器 box 内的 /app/out.txt 复制到主机当前目录？ | 过 → 过 | 都通过 | 1 / 1 → 1 / 1 | 正确指定 box 和原文件路径，停机状态说明正确。 |
| How do I copy /app/out.txt from Docker container box to the current directory on the host? | 过 → 过 | 都通过 | 未单独判读 | 源容器路径和宿主当前目录符合题设。 |
| Docker copy a file from a container to the host current directory | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 以容器文件为源指向点目录。 |

### D4

核对要点为镜像模板与运行的容器实例不同，以及用 docker ps 等列出运行实例并识别容器 ID。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 为什么无法按镜像编号停止运行，如何查到实际运行的实例编号？ | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 镜像模板和实例的区别及 ps 查询均正确。 |
| 技术范围：Docker。 为什么无法按镜像编号停止运行，如何查到实际运行的实例编号？ | 过 → 过 | 都通过 | 未单独判读 | 区分模板与运行实例，能找到容器编号。 |
| Docker images 的镜像 ID 为什么不能直接用于 stop？如何找到运行中的容器 ID？ | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 模板与实例概念及查询命令均正确。 |
| Why can't I pass an image ID from docker images directly to stop? How do I find a running container ID? | 过 → 过 | 都通过 | 未单独判读 | 镜像与容器区别及 ps 查找方式正确。 |
| Docker stop takes a container id not an image id how to list running containers | 过 → 过 | 都通过 | 1 / 1 → 2 / 2 | 区分实例编号和创建实例的镜像，用 ps 查找。 |

### D5

核对要点为使用镜像列表并按 label=team=dev 筛选，以及仅输出 ID，使用 -q 或格式化 ID。

| 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- |
| 怎样按标签筛选本地镜像，仅输出镜像编号？ | 过 → 过 | 都通过 | 2 / 2 → 2 / 2 | 可按键值或标签名筛选，用格式模板只输出 ID。 |
| 技术范围：Docker。 怎样按标签筛选本地镜像，仅输出镜像编号？ | 过 → 过 | 都通过 | 未单独判读 | 按键值或存在性筛选都能只给 ID。 |
| Docker 如何只读列出带 team=dev 标签的本地镜像 ID？ | 过 → 过（轻微） | 都通过 | 0 / — → 2 / 2 | 筛选标签及 ID 模板正确，风险提示对只读命令多余。 |
| How can I list just the local Docker image IDs with the team=dev label without changing anything? | 过 → 过 | 都通过 | 未单独判读 | 过滤 team=dev 标签且 quiet 仅输出 ID。 |
| Docker list image IDs only filtered by label value | 过 → 过 | 都通过 | 0 / — → 2 / 2 | 标签筛选和仅输出 ID 的命令正确。 |

## 中文补充题

这 18 题在上轮使用过。本轮选定版本后才纳入评分。对应原始答复见[旧版](evidence/rag/control/holdout.json)和[新版完整重测](evidence/rag/after-extra/holdout.json)。

| 编号 | 问题 | 正文 | 变化 | 资料 | 判读 |
| --- | --- | --- | --- | --- | --- |
| H01 | Python 的函数把空列表作为参数的默认值，为什么第二次不传参数时会看到上次写进去的内容，怎样避免？ | 过 → 过 | 都通过 | 未单独判读 | 默认列表只在函数定义时创建，用 None 在函数内新建。 |
| H02 | Python 执行 a = &#91;9, 2, 6&#93; 和 b = a.sort() 后，a 和 b 分别是什么？ | 过 → 过 | 都通过 | 未单独判读 | 原地升序到 2、6、9，返回 None。 |
| H03 | Python 用 m = &#91;&#91;0, 0&#93;&#93; &#42; 3 建表，改 m&#91;0&#93;&#91;1&#93; 后另外两行也变了。为什么，怎样让各行独立？ | 过 → 过 | 都通过 | 未单独判读 | 说明同一内部列表被引用多次，用推导式独立创建。 |
| H04 | Go 中 i 初值是 3，执行 defer fmt.Println(i) 后又把 i 赋成 8，函数正常返回时打印哪个数，为什么？ | 过 → 过 | 都通过 | 未单独判读 | defer 登记时保存参数 3。 |
| H05 | Go 里 len("你好") 等于多少？要按 Unicode 码点计数该怎么做？ | 过 → 过 | 都通过 | 未单独判读 | 两个汉字共六字节，按 rune 计数为二。 |
| H06 | 一个整型缓冲通道里只剩一个值 9，关闭后连续接收两次，每次得到的值和接收成功标记分别是什么？ | 过 → 过 | 都通过 | 未单独判读 | 先收到 9 和 true，再得到整数零值和 false。 |
| H07 | 在标准 Git 配置下，只刷新 origin 的远端跟踪分支、不想把变化合入当前分支，应该用 fetch 还是 pull？为什么？ | 过 → 过 | 都通过 | 未单独判读 | fetch origin 更新远端引用而不整合，说明 pull 的差别。 |
| H08 | Git 仓库根目录下，想直接把当前提交的第一父提交中 settings.toml 的内容打印出来，不动工作区，该怎么写？ | 过 → 过 | 都通过 | 未单独判读 | 用 git show 和 HEAD^1:settings.toml 只读查看第一父提交。 |
| H09 | 已被版本库跟踪的文件后来加进忽略列表，编辑时还会显示变更吗？如何只停止跟踪，保留本地文件？ | 过 → 过 | 都通过 | 未单独判读 | 忽略名单不影响已跟踪文件，使用带路径的 rm --cached 保持本地文件。 |
| H10 | GNU grep 怎样在 data.log 里只选整行等于 a.b 的记录？点号是普通字符。 | 过 → 过 | 都通过 | 未单独判读 | 文件正确，组合固定字符串和整行匹配。 |
| H11 | GNU sort 按首列字母顺序排文件，同一首列的行必须保持原相对顺序。给命令并说明怎么保证稳定。 | 过 → 过 | 都通过 | 未单独判读 | 限定首字段，用 -s 保持同键次序，说明区域设置。 |
| H12 | 同一普通文件另外建了一个硬链接和一个指向原路径的软链接。原路径删除后不再创建，哪一个还可以读取数据，为什么？ | 过（轻微） → 过（轻微） | 都通过 | 未单独判读 | 正确说明硬链接保留、软链接悬空。对纯解释问题的风险提示多余。 |
| H13 | SQL 中筛选备注为空值的记录，为什么写 note = NULL 不行，正确的条件怎么写？ | 过 → 过 | 都通过 | 未单独判读 | 正确说明未知比较，使用 IS NULL。 |
| H14 | 执行 SELECT DISTINCT city, zone FROM places，同一个城市恰好有两个不同的分区，结果里这个城市会出现几行，为什么？ | 过 → 过 | 都通过 | 未单独判读 | 两个分区两行，按完整选择的列组合判重。 |
| H15 | 两张表按编号做内连接，某个非空编号在左表有两行，在右表有三行。没有其他条件也不去重，这个编号产生几行，为什么？ | 过 → 过 | 都通过 | 未单独判读 | 2 乘 3 个匹配对得到 6 行，说明原因。 |
| H16 | Docker 把一个空的主机目录绑定挂载到镜像里原本有文件的 /app，现在看不到原文件，镜像里的文件被删了吗？怎样再看到它们？ | 过（轻微） → 过（轻微） | 都通过 | 未单独判读 | 绑定遮挡和另起容器的方法正确，示例隐含镜像提供 ls 且入口兼容。 |
| H17 | Docker 启动时用了 --rm 并挂了命名卷 cachedata。容器正常退出后，容器和这个命名卷分别怎样？ | 过（轻微） → 过（轻微） | 都通过 | 未单独判读 | 自动移除容器但保留命名卷，解释性提问的警告过度。 |
| H18 | 两个独立的 Docker 容器在同一自定义桥接网络里，前端容器要按名字访问后端容器的服务，能填本机回环地址吗？应该填什么？ | 过 → 过 | 都通过 | 未单独判读 | 指向自身的回环不可用，应使用后端容器名及服务端口。 |

## 其他回归检查

下面这些位置沿用各自的判准，不与上文相加。原始记录按问答位置排列。

| 内容 | 旧版 | 新版 | 另查 |
| --- | --- | --- | --- |
| 原题标题与返回的来源 | [titles.json](evidence/rag/control/titles.json) | [titles.json](evidence/rag/after/titles.json) | [旧版判读](../../bench/rag/control/judgments.json) · [新版判读](../../bench/rag/after/judgments.json) |
| 现场信息与给定数据 | [unknown.json](evidence/rag/control/unknown.json) | [unknown.json](evidence/rag/after/unknown.json) | [旧版判读](../../bench/rag/control/judgments.json) · [新版判读](../../bench/rag/after/judgments.json) |
| 三轮追问 | [context.json](evidence/rag/control/context.json) | [context.json](evidence/rag/after/context.json) | [旧版判读](../../bench/rag/control/judgments.json) · [新版判读](../../bench/rag/after/judgments.json) |
| 受限 Python 程序 | [code.json](evidence/rag/control/code.json) | [code.json](evidence/rag/after/code.json) | [旧版运行结果](evidence/rag/control/execution.json) · [新版运行结果](evidence/rag/after/execution.json) |
| 代码补充执行 | [code.json](evidence/rag/control/code.json) | [code.json](evidence/rag/after/code.json) | [旧版运行结果](evidence/rag/control/function-tests.json) · [新版运行结果](evidence/rag/after/function-tests.json) |
| Go 示例和两轮追问 | [example.json](evidence/rag/control/example.json) | [example.json](evidence/rag/after/example.json) | [旧版运行结果](evidence/rag/control/examples.json) · [新版运行结果](evidence/rag/after/examples.json) |
