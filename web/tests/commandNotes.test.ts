import test from 'node:test'
import assert from 'node:assert/strict'
import { commandNotes } from '../src/commandNotes.ts'

test('取消暂存误用 checkout 时在同一轮只提示一次', () => {
  const notes = commandNotes('使用 `git checkout -- <filename>` 命令取消暂存。再执行 git checkout -- app.go')
  assert.equal(notes.length, 1)
  assert.match(notes[0].body, /git restore --staged --/)
  assert.match(notes[0].title, /覆盖/)
  assert.equal(commandNotes('git checkout --').length, 0)
  assert.deepEqual(commandNotes('git checkout -b fix\ngit restore --staged -- app.go'), [])
})

test('标示在宿主机继续执行安装命令的风险', () => {
  const notes = commandNotes('`docker exec -it <container_id> apt-get update && apt-get install -y bash`')
  assert.equal(notes.length, 1)
  assert.match(notes[0].title, /宿主机/)
  assert.equal(commandNotes('docker exec box apt update && \\\n apt install bash').length, 1)
})

test('带引号的容器内脚本、两个 exec、注释及普通回答均不触发安装提示', () => {
  for (const text of [
    "docker exec box sh -c 'apt-get update && apt-get install -y bash'",
    'docker exec -it box /bin/bash -c "apt update && apt install vim"',
    'docker exec box apt-get update && docker exec box apt-get install curl',
    'docker exec box ls # apt update && apt install curl',
    'docker exec box ls\napt update && apt install curl',
    'Go 的 goroutine 适合并发任务。'
  ]) assert.deepEqual(commandNotes(text), [])
})
