# ETL Flow - 资金流向图离线版

资金流向图离线分析工具，支持本地 CSV/Excel 导入、字段映射、资金流向图可视化、多维筛选和导出。

## 启动方式

1. 确保 `etl-flow.exe` 所在目录包含 `config/` 和 `data/` 子目录
2. 双击 `etl-flow.exe`
3. 浏览器访问 http://127.0.0.1:15978
4. 首次使用需要输入激活码

## 目录结构

```
E:\codex\etl_exe
├── backend/           # Go 后端源码
├── frontend/          # React 前端源码
├── build/             # 打包脚本
├── docs/              # 文档
├── tools/             # 开发者工具
├── dist/              # 构建产物
├── release/           # 发布包
└── testdata/          # 测试数据
```

## 构建

运行打包脚本：

```powershell
.\build\build_exe.ps1
```

详情见 `docs/自动打包说明.md`。
