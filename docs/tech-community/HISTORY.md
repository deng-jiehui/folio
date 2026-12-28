# 从 Folio 到小年书的早期工程记录

下列内容保留迁移及功能开发的历史。当前运行状态见 [STATUS](STATUS.md)。

- 开工时本地 main 尚无提交或远端，原文件全未跟踪。独立克隆 deng-jiehui/folio 的 65514f7430aaa875a9b333a84b261aedd06d1485，267 个原始文件 SHA-256 差异 0。原版没有 web/、docx/，未改 Git 配置、生产实例或原设计资料。Go 1.26.8 原版带竞争检测单测通过。原版 HTTP 双帖 100 次 P50 15.79、P95 31.77 ms，见 evidence/baseline.json。部分镜像拉取失败，替代构建和脚本在 deploy/tech-community、scripts/community.ps1。
- deploy/mysql/migrate-community.sql 在独立 xnsbaseline 执行两次，v2 回填至 v3。暂停消费者后积压 12 事件，恢复后 32.718 s 搜到 6 篇公开帖，3 篇不可见。隔离下架记录、切换旧索引和空缓存，仅用原版回查双帖，再切回 v3 通过。证据见 evidence/upgrade/。停机保留卷。旧版回滚限隔离只读。
- 帖子、用户、推荐流、段落、检索和问答模块支持草稿、评论治理和存储授权。
- web/ 为 Vue 3 + TS 低饱和玻璃界面。修复空游标、返回丢失展开和滚动，首次独立 Chrome 3 条端到端及两条 Node 单测通过。BGE 实模测试 2 条通过。外部邮件未发送。
- 将数据准备、候选检索和回答判读拆分。旧的本机生成测量不再保存。
- scripts/tech-community/upgrade-lab.ps1 修正注册结果后在 xnsbaseline2 从原版重试。12 条积压恢复 24.09 s，二次迁移、回退查两篇和再前切通过，见 evidence/upgrade-repeat/。web/src/markdown.ts 调整正文层级，web/e2e/privacy.spec.ts 新增 4 项实机全部通过。模型托管脚本校验与预热通过，npm audit --omit=dev 返回 0。
- internal/infra/schema.go 启动前检查升级字段，scripts/community.ps1 校验五个端口、进程与就绪，退出恢复环境。xnscheck3 新建库的集成 race 修复了旧并发测试缺校验器、随机编号偶现手机号误判，六轮撤回通过，全包通过，见 evidence/checks。编辑页保存范围按当前标签页和版本记忆，重开无可靠记录时默认私密，举报后可定位目标评论。320 至 1440 宽度的新增浏览器测试通过。
- 为避免向量不完整时丢失关键词候选，补充了候选保护和独立排序用例。
- internal/post/content.go、handler.go、cache.go、storage.go 与 web/src/api.ts 改为上传直传、阅读按版本核对，图片仅允许作者预览或当前公开正文与封面真实引用。修改前已复现 307、签名与权限问题，xnscheck5 的四项真实存储集成和图片引用测试通过。旧签名需等原期限结束。应用指纹 f9edf6817b12，已更新本机演示 API。下一步从 tmp/validation-03 重跑全包 race、11 项浏览器、迁移，并以新百题问法补充复验。
- 前端新增引用展开与回查。详情、索引、当前权限的复核分别测试。
- scripts/tech-community/{restore-lab,rehearsal}.ps1 增加迁移前备份恢复校验。拒绝非演练项目、缺失文件与校验值错误的测试通过，xnsbaseline3 的原备份在断网无端口的临时 MySQL 独立恢复，2/2 帖子的作者、标题、版本、对象名与基线相符。桶内对象未独立恢复。下一步在新快照中执行 ./scripts/tech-community/upgrade-lab.ps1 -Reference $ref -Project xnsbaseline4。a01 运行中，发现长中文提问误拒及相同命令不同用途的误答，待按整组结果复核。
- 留存升级与回退验证的操作路径，见[部署说明](DEPLOY.md)。
- xnsbaseline4 以原提交双帖为起点，原版搜索 100 次 P50/P95 28.99/35.91 ms，断网 MySQL 和私有 MinIO 各恢复 2/2，原文字节相符；SQL 两遍，回填、积压 12 条 36.449 秒补齐，6 篇可查、3 篇排除、旧版只读回查和重新切入通过，见 evidence/upgrade-verified。xnsfinal 的 API 已更新 a2ddf68c0412，问答与展示页复跑，原始事件和 20 图在 evidence/demo-final。旧版 evidence/final 只作历史。干净副本 xnscheck6 跑全包与定向回归。下一条 ./scripts/community.ps1 up -Project xnsdemo5 -Offset 11000 -Offline -LocalModels -LocalCodes -WebPort 5177。
- web/src/{answer,api,stream}.ts 修复返回时误报撤回、核对原文久等、状态丢失和账号切换期间重放。web/tests/session.test.ts 等 4 条前端单测通过，web/e2e/community.spec.ts 的断网与延迟两条失败用例修复后通过。
- 将公开题库、文档去重与用户可见内容的版本测试分开维护。
- 短屏触摸复现了 320×568 下注册按钮首屏只露出 7.6% 的问题。web/src/styles/base.css 调整后在三个触屏视口通过，见 evidence/touch。摘录、拒答和追问复验见 [双帖记录](evidence/checks/extract-demo.json)。
- 新一轮使用 API 的实验及限制见[RAG 复测](RAG.md)。
