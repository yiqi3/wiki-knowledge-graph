# 指南 01：项目侦察与模块划分

> 本文件是 `wiki-knowledge` 技能的执行指南。在生成任何文档之前，按以下步骤系统性理解项目。**不要跳过任何一步。**

## 〇、项目侦察（必须先做）

### 步骤 0.1：目录树扫描

```
kb_scan_project targetPath=<仓库根>
```

从返回的文件列表中，识别以下关键目录：
- **入口文件**：`index.php`、`app.js`、`main.py`、`server.go` 等
- **配置**：`config/`、`.env`、`*.toml`、`*.yaml`
- **路由**：`routes/`、`src/Core/routes.php`、`router/`
- **控制器/处理器**：`Controllers/`、`handlers/`、`api/`
- **模型/数据层**：`Models/`、`database/`、`migrations/`、`schema.*`
- **服务/业务逻辑**：`Services/`、`Core/`、`lib/`
- **中间件**：`Middleware/`、`middleware/`
- **模板/视图**：`templates/`、`views/`、`resources/views/`
- **前端资源**：`public/assets/`、`static/`、`src/frontend/`
- **测试**：`tests/`、`__tests__/`、`spec/`
- **文档**：`README.md`、`AGENTS.md`、`CLAUDE.md`、`docs/`

### 步骤 0.2：关键文件阅读（按优先级）

**必须读（理解全貌）**：
1. `README.md` / `AGENTS.md` / `CLAUDE.md` — 项目定位、架构说明
2. 入口文件 — 请求如何进入系统
3. 路由文件 — 所有 URL 端点与对应控制器
4. 配置文件 — 系统行为参数
5. 数据库 schema/migrations — 数据模型

**按需读（深入模块时）**：
6. 控制器方法 — 具体业务逻辑
7. 服务类 — 核心算法/外部服务集成
8. 中间件 — 横切关注点（认证、限流、日志）
9. 模型类 — 数据关系与业务规则

### 步骤 0.3：架构判断

读完上述文件后，回答以下问题（在心里，不需要输出）：
- 这是什么架构模式？（MVC / 分层 / 微服务 / 单体 / Serverless）
- 有几个主要业务域？（用户、订单、支付、内容…）
- 数据怎么存？（关系型 / NoSQL / 文件 / 混合）
- 前后端怎么交互？（SSR / SPA / API + 前端分离）
- 有无插件/扩展系统？

**这些答案决定了你的模块划分和 Wiki 分类。**

---

## 一、模块划分决策树

**不要拍脑袋分模块。** 按以下规则从代码结构推导：

### 规则 1：目录即模块

如果项目有清晰的目录划分（如 `src/Controllers/`、`src/Services/`），直接以目录为单位划分模块。

### 规则 2：文件聚类

如果一个目录下有多个不相关的文件（如 `Controllers/` 下有 AuthController、PaymentController、SkinController），按**业务域**拆分为子模块：
- AuthController → 「用户认证」子模块
- PaymentController → 「支付系统」子模块
- SkinController → 「皮肤管理」子模块

### 规则 3：横切主题单独成卡

不属于某个模块、而是跨越多个模块的主题，用横切知识卡片：
- 配置系统、日志系统、错误处理、缓存策略、安全设计、部署体系

### 规则 4：模块粒度控制

- **太大**：一个模块覆盖 20+ 文件 → 拆成子模块
- **太小**：一个模块只有 1 个文件 → 合并到父模块或相关模块
- **合适**：一个模块覆盖 3-10 个紧密相关的文件

### 模块树示例

```
根模块 ""
├── 核心框架（路由/视图/数据库/辅助函数）    ← src/Core/
├── 用户认证与后台管理                      ← src/Controllers/Auth*, Admin*
├── 皮肤库与纹理渲染                        ← src/Controllers/Skinlib*, Texture* + src/Services/Renderer/
├── 用户侧控制器                            ← src/Controllers/Player*, Closet*, Notification*
├── 共享服务与中间件                        ← src/Services/ + src/Middleware/
└── 管理后台                                ← templates/admin/
```