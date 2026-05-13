# Park-Link 实现计划路线图

依据 `docs/superpowers/specs/2026-05-13-park-link-design.md`，整个系统拆成 5 个按顺序推进的子计划，每个都产出可运行、可测试的成果。后端先行（P1–P4），前端最后（P5）。

| 计划 | 范围 | 文件 |
|---|---|---|
| **P1** | 项目骨架、配置、MySQL/迁移、docker-compose、`WechatClient` 与 `Notifier` 接口及 dev stub、JWT、微信网页授权登录、鉴权/角色中间件、用户与车辆 API | `2026-05-13-p1-foundation-auth-users.md` |
| **P2** | 车位（parking_spots）、归属审核（spot_ownership_claims，自助声明+物业审核）、管理员名单导入（参照数据）、空闲规则（availability_rules）、可租车位查询 | `2026-05-13-p2-spots-claims-availability.md` |
| **P3** | 订单（bookings）状态机、通行凭证（access_passes）、访客链接（visitor_links）、下单（auto/approval）、取消、进出场标记、超时/未到的 cron 任务 | `2026-05-13-p3-bookings-passes-visitor-cron.md` |
| **P4** | 账单（billing_records）与月度快照/导出、`PaymentProvider` 接口与记账实现、信用分（credit_events）、通知（微信模板消息/notifications）、纠纷（disputes）、审计日志 | `2026-05-13-p4-billing-credit-notify-dispute-audit.md` |
| **P5** | 响应式 React Web 前端（业主/租客/访客视图）+ 物业管理后台（`/admin`）+ 数据看板 + 持有者收益看板 + 前端测试 | `2026-05-13-p5-web-frontend.md` |

每个子计划完成后再撰写下一个，以便吸收实现中暴露的细节。
