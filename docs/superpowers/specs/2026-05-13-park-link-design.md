# Park-Link 小区车位租借系统 — 设计文档

日期：2026-05-13
状态：已与用户确认，待转入实现计划

## 1. 背景与目标

为**单个小区自用**构建一套车位租借系统：车位持有者把名下固定车位的闲置时段共享出来，业主 / 租客 / 访客可实时查看车位情况并提交租借申请，审批通过（或自动成交）后获得通行凭证，保安核对放行进场停车。

本系统不做多小区 SaaS（不引入租户维度）。门禁 MVP 阶段为纯线上凭证 + 保安人工放行，但通行凭证数据结构按"可被车牌识别道闸消费"的形态设计，预留后期对接。

时间粒度：**小时租为主**，同时支持按天、按月（长期转租）。

计费：**MVP 仅记账**（生成应收/应付明细，物业可导出账单），不接真实支付通道；通过 `PaymentProvider` 接口预留后期接入微信支付。

## 2. 用户角色

一个账号可同时拥有多个角色。

- **车位持有者（Owner）**：名下有车位，挂出空闲时段、设置计费与成交模式、审批申请、邀请访客。
- **租客（Renter）**：任何注册用户默认具备的能力 —— 浏览可租车位、下单、使用通行凭证。不单独存储为角色。
- **访客（Visitor）**：不注册。通过业主分享的带签名 token 的链接，填写姓名/电话/车牌，获得一次性通行凭证。
- **物业管理员（Admin）**：后台审核车位归属、管理用户/车位、处理纠纷、查看全局数据看板、导出账单、核对凭证标记进出场。由管理员授予。

## 3. 技术栈与架构

- **后端**：Go + Gin（HTTP）+ GORM（ORM）+ MySQL；`golang-migrate` 管理 schema 迁移。模块化单体（单进程、单库）。
- **前端**：React + Vite + TypeScript + Tailwind。单个响应式 Web 应用，按角色渲染视图，`/admin` 为物业后台区域，路由懒加载。
- **认证**：仅微信授权登录 —— H5 在微信内打开走公众号网页授权（OAuth2，`snsapi_userinfo`），用 code 换 openid + 用户资料，首次自动建账号；后端签发 JWT。无手机号、无短信验证码。访客走带签名 token 的免登录链接，不需要微信授权。JWT 中间件 + 角色校验中间件。
- **外部依赖抽象为接口**：
  - `WechatClient`：网页授权（code → openid/access_token → 用户信息），dev 环境用 stub 返回固定假数据。
  - `Notifier`：发通知给用户 —— prod 走微信公众号模板消息（按 openid 推送）；dev 环境打印到日志。
  - `PaymentProvider`：MVP 的 `AccountingPayment` 实现只生成 billing_record；接口按"创建支付单 / 查询状态 / 退款 / 回调"设计，后期加 `WechatPayment` 实现。
- **定时任务**：进程内 cron —— 扫描即将到期订单发提醒、标记超时订单并计超时费/记信用事件、生成月度账单快照。

### 后端目录结构

```
cmd/server/                  程序入口、装配、启动 cron
internal/
  platform/                  DB、JWT、配置、WechatClient、Notifier、PaymentProvider、cron、审计日志
  user/                      用户、角色、微信登录、车辆
  spot/                      车位、归属审核、名单导入（参照数据）
  schedule/                  空闲规则（availability_rules）
  order/                     订单（bookings）、状态机、通行凭证、访客链接、取消/超时逻辑
  billing/                   billing_records、月度账单、导出
  notify/                    通知模板、发送（微信模板消息）、notifications 记录
  credit/                    信用分事件与计算
  dispute/                   纠纷工单
  admin/                     后台聚合接口、数据看板
```
每个领域包内分 **handler（HTTP/校验）→ service（业务逻辑/事务）→ repository（数据访问）** 三层。

## 4. 数据模型（核心表）

- **users**：id、wechat_openid（唯一）、wechat_unionid（可空）、nickname、avatar_url、status（启用/冻结）、credit_score（冗余当前分，写入时随 credit_events 一并更新）、created_at。
- **user_roles**：user_id、role（`owner` / `admin`）。renter 为默认能力，不入表。
- **parking_spots**：id、code（车位编号）、area（区域/楼栋）、ref_owner_name（导入名单里的业主姓名/房号，仅作归属审核参照，可空）、owner_user_id（可空，未确认归属时为空）、ownership_status（`unclaimed` / `pending` / `confirmed` / `frozen`）、default_pricing（默认计费规则引用或内嵌）、status（`active` / `disabled`）。
- **spot_ownership_claims**：id、spot_id、user_id、proof（证明材料引用/说明）、status（`pending` / `approved` / `rejected`）、reviewer_user_id、reviewed_at。**所有车位绑定都经此表**：用户微信登录后选/填车位号提交声明 → 物业对照 `ref_owner_name` 等信息审核 → 通过则置 `parking_spots.owner_user_id` 并将 `ownership_status` 改为 `confirmed`。管理员名单导入只创建 parking_spots（`ownership_status = unclaimed`）并填 `ref_owner_name`，不直接绑定。
- **availability_rules**：id、spot_id、kind（`weekly_recurring` / `one_off`）、weekday + start_time + end_time（weekly 用）、start_at + end_at（one_off 用）、deal_mode（`auto` / `approval`）、unit（`hour` / `day` / `month`）、unit_price、effective_from、effective_to、status。
- **vehicles**：id、user_id、plate_no（车牌号）、note（车型备注）。
- **bookings**：id、spot_id、renter_user_id（访客单为空）、visitor_name / visitor_phone / visitor_plate（仅访客单）、vehicle_id（注册用户单）、start_at、end_at、status（`pending_approval` / `confirmed` / `in_progress` / `completed` / `cancelled` / `rejected` / `overdue`）、pricing_snapshot（unit、unit_price、duration、amount_payable、overdue_rate）、source（`renter` / `visitor_link`）、created_at。
- **access_passes**：id、booking_id、spot_code、plate_no、valid_from、valid_to、pass_code、status（`valid` / `used` / `expired` / `revoked`）。**此表结构按门禁系统可直接消费设计（车牌 + 时段 + 车位 + 状态），后期对接道闸即为下发数据源。**
- **visitor_links**：id、token（签名）、spot_id、creator_user_id、max_uses、used_count、expires_at、status。
- **billing_records**：id、booking_id、renter_payable（租客应付）、owner_receivable（持有者应收）、platform_retained（平台留存，可配，默认 0）、period（YYYY-MM，便于按月汇总）、created_at。
- **credit_events**：id、user_id、type（`renter_overdue` / `renter_no_show` / `owner_default` / `manual_adjust` / `recovery` …）、delta（分值变动）、booking_id（可空）、note、created_at。当前信用分 = 基础分 + Σdelta。
- **notifications**：id、user_id、channel（`wechat_template`）、template、content（含跳转链接/参数）、status（`sent` / `failed`）、related_type、related_id、created_at。（访客无微信账号，不入此表 —— 访客信息直接展示在凭证页。）
- **disputes**：id、initiator_user_id、booking_id、description、status（`open` / `processing` / `resolved`）、handler_user_id、resolution、created_at、resolved_at。
- **audit_logs**：id、actor_user_id、action、target_type、target_id、detail、created_at（用于审核、冻结、纠纷处理、账单导出等关键操作）。

### 关键约束

同一车位、同一时间段不允许有两个处于 `confirmed` / `in_progress` 状态的订单。下单在 DB 事务内检查时间重叠，配合行锁 / 唯一约束防并发重复下单。

## 5. 关键业务流程

### A. 持有者挂车位
微信授权登录 → 申请绑定车位（从未绑定车位列表里选车位号，或直接填车位号 + 上传材料 → 写 spot_ownership_claims 待审核）→ 物业对照导入名单的 `ref_owner_name` 审核通过（置 owner_user_id、ownership_status = confirmed）→ 持有者设置 availability_rules（每周重复或单次时段、unit/unit_price、deal_mode）。

### B. 租客下单（小时租为主）
浏览可租车位（列表，可按区域 / 时间筛选；并提供平面图视图，车位按状态着色：空闲可租 / 已租 / 自用 / 不可用）→ 选车位 + 时间段 + 本人车辆 → service 在事务内校验时间重叠与规则匹配 →
- **auto 模式**：直接生成 booking（`confirmed`）+ access_pass，通知租客与持有者。
- **approval 模式**：生成 booking（`pending_approval`），通知持有者；持有者在应用内同意 → 转 `confirmed` + 生成 access_pass + 通知租客；拒绝 → 转 `rejected` 并通知。

### C. 访客通行
业主在自己车位上点"邀请访客" → 生成 visitor_link（token、expires_at、max_uses）→ 把链接发给访客 → 访客打开页面填姓名 / 电话 / 车牌 → 生成访客 booking（占用业主该车位，source = `visitor_link`，记账金额可为 0 或按业主设置）+ access_pass → 页面直接展示凭证（车位号 + 车牌 + 有效时段 + pass_code），保安核对放行。

### D. 进出与完成
- **到达**：保安在管理端 / 凭证查询界面核对 access_pass → 标记 booking `in_progress`、pass `used`。
- **离开**：标记 booking `completed` → 生成 billing_record。
- **超时**：定时任务发现 `now > end_at` 且 booking 仍 `in_progress` → 标记 `overdue` → 通知租客尽快驶离、通知持有者与物业 → 按 overdue_rate 累加 amount_payable → 记 credit_event（`renter_overdue`，扣分）。
- **未到**：到 end_at 仍 `confirmed` 未进场 → 标记 `completed`（按规则可收部分费用）+ 视情况记 credit_event（`renter_no_show`）。
- **持有者爽约**：approval 单长时间未处理，或临时收回已 `confirmed` 的车位 → 取消 booking、通知租客、记 credit_event（`owner_default`，扣分）。

### E. 取消
开始前一定时间内租客可取消（是否扣费可配）；持有者对 `pending_approval` 单可拒绝。

### F. 纠纷
任一方对某 booking 发起 dispute → 物业后台处理（open → processing → resolved）→ 记录 resolution，可关联调整 billing_record 或写 credit_event。

## 6. 物业管理后台（`/admin`）

- **待办**：车位归属审核、待处理纠纷工单。
- **用户管理**：列表 / 按昵称搜索、授予 / 撤销 admin、冻结 / 解冻账号。
- **车位管理**：增删改、Excel 名单批量导入（车位号 ↔ 业主姓名/房号 → 写 parking_spots，`ownership_status = unclaimed`、填 `ref_owner_name`，不自动绑定，等业主自助声明后审核）、停用车位。
- **订单 / 凭证查询**：按车位 / 用户 / 时间 / 状态查询；保安在此界面核对凭证、标记进场 / 离场。
- **纠纷处理**：工单流转、记录结果、触发账单 / 信用调整。
- **数据看板**：全小区车位利用率、活跃订单数、本月成交 / 记账金额、超时次数等。
- **账单导出**：按月导出 billing_records（CSV / Excel），含每位持有者应收、每位租客应付汇总。

## 7. 通知

统一走 `Notifier` —— prod 发微信公众号模板消息（按用户 openid 推送，带跳转链接），dev 环境打印到日志；站内同时保留 notifications 列表可查。触发点（各对应一个模板）：下单成功、收到审批请求、审批通过 / 拒绝、即将到期（结束前 N 分钟）、已超时、被取消 / 收回、纠纷状态变更。访客无微信账号，相关信息直接展示在其凭证页。

## 8. 信用分

- 每人初始基础分（默认 100，可配）。
- 扣分事件：`renter_overdue`、`renter_no_show`、`owner_default` 等，分值在配置里调。
- 恢复 / 加分：按时间自然恢复（cron）或管理员手动调整（`manual_adjust`）。
- 作用：低于阈值时下单 / 挂位受限并提示。分数与流水对用户可见。

## 9. 持有者收益看板

本月共享时段数、各订单（记账）收入、车位利用率、历史趋势。

## 10. 支付（预留）

`PaymentProvider` 接口形状：创建支付单 / 查询状态 / 退款 / 处理回调。MVP 的 `AccountingPayment` 实现：只生成 billing_record，不发起真实收款。后期新增 `WechatPayment` 实现并接入回调即可，无需改动上层业务。

## 11. 测试策略

- **单元测试（重点 service 层）**：微信 code 换 openid 后的建/认账号、时间重叠校验、计费 / 超时费计算、信用分累计、访客 token 签发与校验、access_pass 状态机、booking 状态机。用接口 mock 掉 DB / WechatClient / Notifier / 支付。遵循 TDD：先写失败测试再实现。
- **仓储层测试**：用 dockertest（或本地 MySQL）跑真实 SQL，验证关键查询与"同车位同时段唯一"约束。
- **HTTP 集成测试**：`httptest` 起 Gin router，覆盖各角色核心 API 流程（登录、挂位、下单 auto / approval、访客链接、取消、超时定时任务、后台审核 / 导出）。
- **前端**：Vitest + Testing Library 覆盖关键交互（下单表单校验、凭证页、审批操作）；可选一条 Playwright 端到端冒烟。

## 12. 非功能要点

- 配置走环境变量：DB DSN、JWT 密钥、微信公众号 AppID / AppSecret、各通知模板 ID、各类阈值 / 费率 / 有效期（基础信用分、扣分值、即将到期提醒提前量、取消免费窗口、访客链接默认有效期等）。
- 时区固定 `Asia/Shanghai`；时间统一以 UTC 存储。
- 所有"成交"类操作在 DB 事务内完成，配合行锁 / 唯一约束防并发重复下单。
- 接口鉴权：JWT 中间件 + 角色校验；访客接口只认有效签名 token。
- 结构化日志；关键操作（审核、冻结、纠纷处理、账单导出）写 audit_logs。
- 部署：后端单二进制 + MySQL；前端静态文件由后端或 Nginx 托管；提供 `docker-compose` 便于本地起全套（含 MySQL）。

## 13. 明确不做（当前范围外）

- 多小区 / 多租户。
- 真实支付通道（仅预留接口）。
- 门禁硬件 / 道闸对接（仅预留凭证数据结构）。
- 原生 App / 微信小程序（仅响应式 Web）。
