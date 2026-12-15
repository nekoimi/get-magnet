# 试衣人台模型

`web/src/lib/mannequin.glb` 使用 MakeHuman Community 仓库的两份资产制作。两份源文件的头部均声明于 2020 年 9 月按 [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) 发布。

- [hm08 基础网格](https://github.com/makehumancommunity/makehuman/blob/a8bc2d54ff0ac92e78ff71431b1023eda42bf482/makehuman/data/3dobjs/base.obj)
- [成年女性形态目标](https://github.com/makehumancommunity/makehuman/blob/a8bc2d54ff0ac92e78ff71431b1023eda42bf482/makehuman/data/targets/macrodetails/caucasian-female-young.target)

原始资产署名包括 Data Collection AB、Joel Palmius、Jonas Hauquier 及形态目标的原作者 Manuel Bastioni。模型取自服装辅助网格和手部网格，重新调整站姿、细分表面、划分衣物边界并添加简化头部和发髻。模型不包含演员照片或面部特征。

## 更换模型时需保留的约定

- 首个场景节点是带三角形索引的单个网格。Y 轴向上，足底为 0，头顶为 100，正面朝向 +Z。
- 五个相对形变目标按 `bust`、`waist`、`hip`、`build`、`profile` 排列，分别控制胸围、腰围、臀围、四肢和胸部形状。仅改变 X 和 Z 坐标，确保横截面高度固定。
- 自定义顶点属性 `_FIT` 的第一分量是手臂权重，用于在计算截面时排除手臂。第二分量区分衣物主体（0）、手和头（1）及头发（2）。衣领、袖口、腰带和鞋口分界对应 `renderMannequin.ts` 中的高度。
- `measurements.ts` 统一定义三围的标注和取样高度。`mannequin.ts` 在各高度求横截面凸包周长，模拟拉紧的卷尺。调整形变时应同时检查正常尺寸、超限提示和辅助参数对围度的影响。

在仓库根目录运行 `pnpm --dir web test`，测试会读取实际 GLB，校验拟合后的三围和不同视角的投影。
