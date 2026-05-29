# ETL Flow 任务计划

## 目标
构建可离线分发的资金流向图分析工具 Windows 单二进制发行版。

## 阶段

### 阶段一：基础框架
- 搭建 Go 后端项目结构 (cmd/ internal/ config/)
- 搭建 React 前端项目结构 (Vite + Ant Design + ReactFlow)
- 配置文件管理 (config.json)

### 阶段二：核心功能
- ETL 流水线 (上传 → 解析 → 清洗 → 去重 → 导出)
- 多提供商识别 (支付宝/微信/银行)
- 资金流向图构建与可视化
- 列映射与自定义规则

### 阶段三：打包与分发
- 构建脚本 (build_exe.ps1)
- 快速重构建脚本 (rebuild_fast.ps1)
- 发布包打包 (build_release.ps1)
- 离线环境检查 (check_offline.ps1)
- 激活码机制 (license-gen.exe, machine-code.exe)

### 阶段四：质量保障
- 单元测试 (Go testing)
- 自动构建验证
- 离线可用性验证

## 目录结构

```text
backend/          Go 后端 (cmd/ internal/ config/ data/)
frontend/         React 前端 (Vite + TypeScript)
build/            构建/打包脚本
docs/             文档
tools/            开发者辅助工具
dist/             构建产物 (etl-flow.exe 等)
release/          发布 ZIP 包
testdata/         测试数据
```

## 关键技术选型

| 组件 | 技术 |
|------|------|
| 后端 | Go 1.25 + Gin |
| 前端 | React 19 + Vite 8 + Ant Design 5 + @xyflow/react |
| 存储 | 纯文件系统 |
| 导出 | PNG/SVG/Mermaid/DOT/GraphML/draw.io/XMind/CSV |
| 激活 | 机器码 + 激活码离线验证 |
