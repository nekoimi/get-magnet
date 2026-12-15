# get-magnet 设计资料

[原始架构与迁移提案](proposal.md) · [使用指南](../guide.md) · [正式控制台源码](../../web/src/)

## 离线交互原型

在本地用浏览器打开 [prototypes](prototypes/) 下的 HTML 文件。页面使用模拟数据，刷新即可重置。无需启动服务、安装依赖或连接外站。复制和导出会操作本机剪贴板或下载示例文件。

| 原型 | 建议试用路径 | 对应实现 |
| --- | --- | --- |
| [资料库与采集记录](prototypes/index.html) | 按 `/` 搜索「林夏」，打开详情后按 Esc 返回。发起模拟采集，再到「采集记录」查看本次新增 | [资料库](../../web/src/Library.tsx) · [执行记录](../../web/src/Runs.tsx) |
| [演员收藏](prototypes/favorite-actors.html) | 在「演员管理」切换星标，回到列表筛选含收藏演员的影片 | [演员操作](../../web/src/ActorActions.tsx) |
| [影片收藏](prototypes/favorite-films.html) | 点击书签，切换到「收藏影片」，取消收藏后尝试撤销 | [影片书签](../../web/src/Bookmarks.tsx) |
| [系列收藏](prototypes/favorite-series.html) | 打开「系列管理」，收藏一个系列，核对单部影片的书签保持不变 | [系列管理](../../web/src/Series.tsx) |

四个原型分别记录不同阶段的交互，互不共享数据。资料库样板使用 [console.css](prototypes/console.css) 和 [console.js](prototypes/console.js)，三个收藏原型共用 [favorites.css](prototypes/favorites.css)，影片和系列页另共用 [bookmarks.css](prototypes/bookmarks.css)。交互脚本保留在各自的 HTML 内。独立拷贝时请保留整个 `prototypes/`，包括 [字体、图标和许可证](prototypes/assets/)。

## 设计与实现对照

| 主题 | 初版提案 | 当前实现 |
| --- | --- | --- |
| 采集 | 单一站点规则和单批运行 | [采集调度](../../internal/collect/)与[站点解析](../../internal/source/)分开，手动和定时任务共用持久化队列 |
| 数据 | 两张核心表，按来源与编号去重 | [全局编号去重](../guide.md#全局编号与多来源)，分别保留站点来源、磁力链接和演员关联。表结构见[数据库迁移](../../internal/store/migrations/) |
| 资料库 | 表格优先，详情抽屉宽 520px | 默认封面卡片，可切换列表。桌面详情按视口调节宽度，封面和资料并排，手机全屏 |
| 收藏 | 分别试验演员、影片和系列收藏 | 星标、书签、系列收藏彼此独立，支持[系列追更与定向采集](../guide.md#系列追更与定向采集) |

## 专题设计

- [演员头像与影片资料补全方案](avatar-and-metadata.md)记录 Gfriends 与 MetaTube 调研、历史样本统计，以及头像补缺、双语标题、影片资料与简介翻译的六期计划。
- [图片存储与维护](../image-storage.md)涵盖头像、封面、来源选择、自动重试和清理。
- [演员体型模型](../mannequin.md)记录模型来源和形变约定。
- [影片简介补全方案](../film-synopsis.md)保留早期来源评估和交互设计。
