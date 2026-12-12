# 回复：关于 embedding.enabled: false 和反斜杠路径

## 一、路径反斜杠：不是 bug，不用管

你看到 `test\\vector-parallel.test.mjs` 这种双反斜杠，是 Windows 上路径的正常写法。它在 JSON 里被转义成 `\\\\`，所以在日志里看着像"多了"。这跟语义通道开不开没有任何关系，不用按这个方向查。

## 二、embedding.enabled: false：我这边复现不出来

我在 Linux 上用和你相同的方式（走 MCP 通道，模拟客户端调用）调了两次：

**调 kb_stats** —— 正常返回统计，没报错。

**调 kb_index（建索引）** —— 返回的 embedding 那一项是：

```json
"embedding": {
  "enabled": true,
  "provider": "local",
  "name": "transformers:Xenova/bge-small-zh-v1.5",
  "dim": 512
}
```

日志同时打出：

```
[embedding] 已接入 transformers.js：Xenova/bge-small-zh-v1.5
```

**所以同样的代码在这台机器上是 enabled: true。** 这不是逻辑写错了。

## 三、我怀疑的真正原因：你的版本还是旧的

你说"单独测 getEmbedder 成功，通过 MCP 调用却是 false"——这个不一致本身很可疑。

最可能的解释：**你那次跑的还是修复前的代码。** 修复前 Windows 上那个路径 bug 会导致：

- 模型缓存目录被拼成 `E:\E:\ai\...`，模型加载失败
- 探测失败 → 返回 null → `enabled: false`

而你"单独测 getEmbedder 成功"，可能是你在别的地方（比如换了工作目录、或设了 `WIKI_EMBED_CACHE` 环境变量）跑的一次独立测试，那次碰巧绕过了 bug。**两件事发生在不同条件下，不是同一进程里的矛盾。**

## 四、请你做两件事确认

**第 1 件：确认版本**

```bash
git log -1 --oneline
```

应该看到 `6312312`。如果你看到的是 `a10d531`，那就是旧版本，**先升级再测**：

```bash
git pull origin main
npm install
```

**第 2 件：升级后重新调一次 kb_index**

调完看返回里的 embedding 那一项：

- **如果是 true** → 就是旧版本的问题，已经修好了。
- **如果还是 false** → 还有第二处 Windows 专属问题。请把下面这些一起贴给我：

  1. 你调 kb_index 时传的完整参数（有没有带 files 文件列表？带不带会影响走哪条代码路径）
  2. 服务端 stderr 的完整输出（带 `[embedding]` 前缀的那几行）
  3. `.cache/hf` 目录下有没有东西：
     ```bash
     dir .cache\hf
     ```

## 五、顺便提醒

你上次报告里提到的 `E:\E:\ai\wiki-knowledge-graph\.cache\hf\...` 这个报错，**在新版本里已经修掉了**。升级后如果还看到这个路径，说明版本没更新成功。

---

**总结一句**：反斜杠不用查；false 大概率是旧版本，升级后重测一次就能确定。如果升级后还是 false，把上面三样东西贴过来，我这边继续查。
