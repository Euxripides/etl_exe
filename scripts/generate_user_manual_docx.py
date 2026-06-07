from pathlib import Path

from docx import Document
from docx.enum.section import WD_SECTION
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.shared import Inches, Pt, RGBColor


ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
SCREENSHOTS = DOCS / "manual_screenshots"
OUTPUT = DOCS / "ETL_Flow_离线版使用说明.docx"


def set_cell_shading(cell, fill):
    tc_pr = cell._tc.get_or_add_tcPr()
    shd = OxmlElement("w:shd")
    shd.set(qn("w:fill"), fill)
    tc_pr.append(shd)


def set_cell_text(cell, text, bold=False):
    cell.text = ""
    p = cell.paragraphs[0]
    run = p.add_run(text)
    run.bold = bold
    run.font.name = "微软雅黑"
    run._element.rPr.rFonts.set(qn("w:eastAsia"), "微软雅黑")
    run.font.size = Pt(9)


def set_run_font(run, size=None, bold=None, color=None):
    run.font.name = "微软雅黑"
    run._element.rPr.rFonts.set(qn("w:eastAsia"), "微软雅黑")
    if size:
        run.font.size = Pt(size)
    if bold is not None:
        run.bold = bold
    if color:
        run.font.color.rgb = RGBColor(*color)


def add_para(doc, text="", style=None):
    p = doc.add_paragraph(style=style)
    if text:
        r = p.add_run(text)
        set_run_font(r, 10.5)
    return p


def add_bullets(doc, items):
    for item in items:
        p = doc.add_paragraph(style="List Bullet")
        r = p.add_run(item)
        set_run_font(r, 10)


def add_steps(doc, items):
    for item in items:
        p = doc.add_paragraph(style="List Number")
        r = p.add_run(item)
        set_run_font(r, 10)


def add_note(doc, title, body, fill="EAF3FF"):
    table = doc.add_table(rows=1, cols=1)
    table.autofit = True
    cell = table.cell(0, 0)
    set_cell_shading(cell, fill)
    p = cell.paragraphs[0]
    r = p.add_run(title + "：")
    set_run_font(r, 9.5, bold=True, color=(21, 101, 192))
    r = p.add_run(body)
    set_run_font(r, 9.5)
    doc.add_paragraph()


def add_screenshot(doc, filename, caption, width=6.4):
    path = SCREENSHOTS / filename
    if not path.exists():
        return
    p = doc.add_paragraph()
    r = p.add_run(caption)
    set_run_font(r, 9, bold=True, color=(70, 70, 70))
    p.paragraph_format.keep_with_next = True
    pic = doc.add_picture(str(path), width=Inches(width))
    doc.paragraphs[-1].alignment = WD_ALIGN_PARAGRAPH.CENTER
    doc.add_paragraph()


def add_heading(doc, text, level):
    p = doc.add_heading(level=level)
    p.text = ""
    r = p.add_run(text)
    size = 16 if level == 1 else 13 if level == 2 else 11
    color = (20, 68, 136) if level <= 2 else (30, 55, 90)
    set_run_font(r, size=size, bold=True, color=color)
    return p


def add_key_value_table(doc, rows):
    table = doc.add_table(rows=len(rows), cols=2)
    table.style = "Table Grid"
    for idx, (key, value) in enumerate(rows):
        c0, c1 = table.rows[idx].cells
        set_cell_shading(c0, "F3F6FA")
        set_cell_text(c0, key, bold=True)
        set_cell_text(c1, value)
    doc.add_paragraph()


def build_doc():
    doc = Document()
    section = doc.sections[0]
    section.top_margin = Inches(0.55)
    section.bottom_margin = Inches(0.55)
    section.left_margin = Inches(0.62)
    section.right_margin = Inches(0.62)

    styles = doc.styles
    styles["Normal"].font.name = "微软雅黑"
    styles["Normal"]._element.rPr.rFonts.set(qn("w:eastAsia"), "微软雅黑")
    styles["Normal"].font.size = Pt(10.5)
    for style_name in ["List Bullet", "List Number"]:
        styles[style_name].font.name = "微软雅黑"
        styles[style_name]._element.rPr.rFonts.set(qn("w:eastAsia"), "微软雅黑")
        styles[style_name].font.size = Pt(10)

    title = doc.add_paragraph()
    title.alignment = WD_ALIGN_PARAGRAPH.CENTER
    r = title.add_run("ETL Flow 离线版使用说明")
    set_run_font(r, 20, bold=True, color=(17, 61, 122))
    subtitle = doc.add_paragraph()
    subtitle.alignment = WD_ALIGN_PARAGRAPH.CENTER
    r = subtitle.add_run("从激活到导入、建图、穿透、详情查看、导出与数据库导入")
    set_run_font(r, 10.5, color=(80, 80, 80))
    meta = doc.add_paragraph()
    meta.alignment = WD_ALIGN_PARAGRAPH.CENTER
    r = meta.add_run("适用版本：ETL Flow Windows 离线版    编制日期：2026-06-07")
    set_run_font(r, 9, color=(110, 110, 110))

    add_note(
        doc,
        "使用前提",
        "本软件为本机离线部署形态，前后端包含在同一个 etl-flow.exe 中。首次使用必须先完成授权激活；授权成功后才能使用数据导入、建图、详情和导出等功能。",
    )

    add_heading(doc, "目录", 1)
    toc = [
        "1. 启动与激活",
        "2. 主界面和画布",
        "3. 来源数据导入",
        "4. 字段映射与模板说明",
        "5. 筛选分析和生成图",
        "6. 图谱查看、全局设置和数据穿透",
        "7. 主体详情、连接管理和线条详情",
        "8. 数据库导入",
        "9. 图谱导出",
        "10. 常见问题与核对方法",
    ]
    add_bullets(doc, toc)

    add_heading(doc, "1. 启动与激活", 1)
    add_heading(doc, "1.1 启动程序", 2)
    add_steps(
        doc,
        [
            "进入离线包目录，双击 etl-flow.exe 或运行配套启动脚本。",
            "程序启动后，用浏览器打开 http://127.0.0.1:15978。",
            "如果页面能打开但显示激活界面，说明服务已正常启动，只需要继续完成授权。",
        ],
    )
    add_key_value_table(
        doc,
        [
            ("服务地址", "http://127.0.0.1:15978"),
            ("健康检查", "http://127.0.0.1:15978/api/health"),
            ("授权文件位置", r"C:\ProgramData\ETLFlow\license.dat"),
            ("运行方式", "离线单机运行，前端页面由本地后端服务提供。"),
        ],
    )

    add_heading(doc, "1.2 首次激活", 2)
    add_screenshot(doc, "01-activation.png", "图 1：首次打开时的激活界面")
    add_steps(
        doc,
        [
            "在激活页面点击“生成机器码”或直接复制页面显示的机器码。",
            "将机器码提交给管理员或授权工具生成激活码、激活文件。",
            "如果拿到的是激活码，粘贴到“激活码”输入框，点击“激活”。",
            "如果拿到的是激活文件，点击“导入激活文件”，选择 .act 文件后提交。",
            "激活成功后页面会进入主界面；后续再次打开软件时会自动读取本机授权。",
        ],
    )
    add_note(
        doc,
        "注意",
        "激活和机器硬件信息绑定。更换电脑、系统重装或硬件信息发生明显变化时，原授权可能无法继续使用，需要重新生成机器码并申请新授权。",
        fill="FFF7E6",
    )

    add_heading(doc, "1.3 授权异常处理", 2)
    add_bullets(
        doc,
        [
            "提示未授权：确认是否已导入正确激活码或激活文件，并检查系统时间是否正确。",
            "提示机器不匹配：当前电脑不是生成授权时使用的机器，需要重新申请授权。",
            "提示授权过期：联系管理员生成新的授权。",
            "激活后仍停留在激活页：刷新页面或重新打开 http://127.0.0.1:15978。",
        ],
    )

    add_heading(doc, "2. 主界面和画布", 1)
    add_screenshot(doc, "02-main-empty.png", "图 2：授权后的主界面")
    add_bullets(
        doc,
        [
            "左侧为当前画布和图层管理区域，用于查看已生成的图层、切换图层、清空画布或删除图层。",
            "中间为图谱画布，用于查看主体节点、交易关系线、金额和笔数。",
            "右侧为数据导入、字段映射、筛选分析、主体筛选、关系过滤、路径追踪、全局设置和导出入口。",
            "右上角“+”按钮可手动新增主体节点，适用于补充人工判断的主体或临时关系。",
        ],
    )

    add_heading(doc, "3. 来源数据导入", 1)
    add_heading(doc, "3.1 打开来源数据窗口", 2)
    add_screenshot(doc, "03-source-modal-empty.png", "图 3：来源数据选择窗口")
    add_steps(
        doc,
        [
            "点击右侧“选择来源数据”。",
            "选择上传文件或输入本机文件路径。大文件建议使用本机路径方式，避免浏览器上传消耗额外时间。",
            "支持 Excel 和 CSV 文件，常见格式包括 .xlsx、.xls、.csv。",
            "确认文件后点击导入，等待导入进度完成。",
        ],
    )
    add_screenshot(doc, "04-source-modal-path.png", "图 4：通过本机路径导入数据")
    add_screenshot(doc, "05-imported-summary.png", "图 5：导入完成后的统计信息")
    add_note(
        doc,
        "大文件建议",
        "大 Excel 应使用本机路径导入，后端会按需读取文件并显示进度。不要在导入过程中关闭程序；导入完成后再做字段映射和建图。",
    )

    add_heading(doc, "3.2 导入结果说明", 2)
    add_bullets(
        doc,
        [
            "“行已导入”表示本次文件中已识别到的数据行数。",
            "“主体”表示根据交易方和对手方识别出的主体数量。",
            "“关系”表示按交易方向聚合后的主体间交易关系数量。",
            "如果导入后没有主体或关系，通常是字段映射缺失、金额/方向字段为空，或模板列名不匹配。",
        ],
    )

    add_heading(doc, "4. 字段映射与模板说明", 1)
    add_screenshot(doc, "06-mapping-modal.png", "图 6：字段映射与模板说明")
    add_heading(doc, "4.1 字段映射用途", 2)
    add_para(
        doc,
        "字段映射用于告诉系统每一列的业务含义。导入不同来源的数据时，列名可能不同，但只要映射到统一字段，后续建图、筛选、详情和导出都能按同一套规则工作。",
    )
    add_key_value_table(
        doc,
        [
            ("交易方户名", "本方主体名称。一个户名可能对应多个交易卡号。"),
            ("交易方账户/卡号", "本方账号或银行卡号。选择卡号筛选时以卡号为准。"),
            ("交易方身份证号", "本方证件号，用于辅助识别主体。"),
            ("交易方标签", "本方已有标签，可用于分析和备注。"),
            ("交易时间", "交易发生时间，用于时间筛选、详情排序和数据穿透时间判断。"),
            ("交易金额", "交易金额，用于线条金额汇总和关系过滤。"),
            ("收付标志", "交易方向，通常为“进”“出”或可映射到进/出含义的值。"),
            ("交易对手账卡号", "对手方账号或卡号。"),
            ("对手户名", "对手方名称。"),
            ("对手身份证号", "对手方证件号。"),
            ("交易流水号", "单笔交易唯一标识，用于明细追溯和去重判断。"),
            ("摘要说明/备注", "业务说明字段，可做模糊或精确筛选。"),
        ],
    )
    add_heading(doc, "4.2 映射规则建议", 2)
    add_bullets(
        doc,
        [
            "交易金额、交易时间、收付标志、交易方账户或交易方户名至少要能识别，否则图谱很容易为空。",
            "交易流水号不是画线的唯一条件，但建议保留，后续查看线条详情时可以直接回溯到原始流水。",
            "户名和卡号是一对多关系：只选择户名时，系统应分析该户名下所有卡号；同时选择户名和卡号时，以卡号为准。",
            "历史数据导入入口已删除，重新分析历史文件时请使用原始文件路径重新导入。",
        ],
    )

    add_heading(doc, "5. 筛选分析和生成图", 1)
    add_screenshot(doc, "07-filter-build-panel.png", "图 7：筛选条件和生成图按钮")
    add_heading(doc, "5.1 基础筛选逻辑", 2)
    add_key_value_table(
        doc,
        [
            ("交易方户名", "按本方户名筛选。选择户名时，包含该户名关联的所有卡号。"),
            ("交易方账户/卡号", "按本方账号精确筛选。若同时选户名和卡号，以卡号为准。"),
            ("交易对手户名", "按对手方名称筛选。可用于查某一对手与本方主体的往来。"),
            ("交易对手卡号", "按对手方账号精确筛选。"),
            ("交易流水号", "按流水号精确定位交易。适合已知流水号时追踪单笔或少量交易。"),
            ("摘要说明", "支持“模糊匹配”和“精确匹配”。模糊匹配表示包含关键字即可命中；精确匹配表示字段内容必须完全一致。"),
            ("备注", "支持“模糊匹配”和“精确匹配”，逻辑同摘要说明。"),
            ("进出标志", "选择“进”或“出”后，只分析对应方向的交易。"),
            ("时间范围", "只纳入开始时间和结束时间之间的交易。"),
        ],
    )
    add_heading(doc, "5.2 生成图", 2)
    add_steps(
        doc,
        [
            "先确认来源数据已导入，字段映射已保存。",
            "在筛选分析区选择主体、卡号、流水号、摘要、备注、方向或时间范围。",
            "点击“计算并生成图”。",
            "右侧提示生成成功后，中间画布会显示主体节点和关系线。",
            "如勾选“追加到当前画布”，新生成的结果会叠加到当前图层；不勾选时会生成新的分析结果。",
        ],
    )
    add_note(
        doc,
        "无数据提示",
        "如果出现“当前筛选条件下无数据”，先检查筛选值是否和映射字段一致，再放宽时间、方向、户名或卡号条件。卡号筛选必须命中交易方账户或对手方卡号字段中的真实值。",
        fill="FFF7E6",
    )

    add_heading(doc, "6. 图谱查看、全局设置和数据穿透", 1)
    add_screenshot(doc, "08-generated-graph.png", "图 8：生成后的图谱画布")
    add_heading(doc, "6.1 节点和线条显示", 2)
    add_bullets(
        doc,
        [
            "节点显示优先使用户名；有户名时显示户名，没有户名时不显示户名行。",
            "卡号在节点内换行显示，便于区分同名不同卡。",
            "线条表示两个主体之间的交易关系，线条文字通常显示汇总金额和交易笔数。",
            "箭头方向表示资金流向。方向依赖收付标志和字段映射，请先确认映射正确。",
        ],
    )

    add_heading(doc, "6.2 全局工具栏", 2)
    add_screenshot(doc, "12-global-toolbar.png", "图 9：全局工具栏和画布设置")
    add_bullets(
        doc,
        [
            "缩放：放大、缩小、适配画布，适合在大图中定位主体。",
            "布局锁定：锁定后避免拖拽误操作；解除锁定后可拖动节点整理布局。",
            "关系显示：可设置线条标签、线型、箭头模式、线宽、颜色和渲染数量。",
            "主体多选：用于在画布中快速聚焦多个主体。",
        ],
    )

    add_heading(doc, "6.3 数据穿透", 2)
    add_screenshot(doc, "13-data-penetration-on.png", "图 10：开启数据穿透")
    add_para(
        doc,
        "数据穿透不是建图前的筛选条件，而是在已生成图谱后自由开启的扩展分析能力。以基准主体 B 为例，如果当前可见关系是 A → B → C，开启穿透后会保留 A 转给 B 的可见入账关系，并继续向后查找 B 转出的后续关系。向后穿透的交易时间必须大于该主体的“最早可见入账时间”。",
    )
    add_bullets(
        doc,
        [
            "开启后，支持穿透的主体右侧会显示“+”和“-”。",
            "点击“+”展开后续流向，点击“-”折叠已展开的后续节点和关系。",
            "穿透以当前画布已有关系为基准，不会重新替代原始筛选建图结果。",
            "若主体没有可见入账时间，或后续交易不满足时间条件，展开后可能没有新增关系。",
        ],
    )

    add_heading(doc, "7. 主体详情、连接管理和线条详情", 1)
    add_heading(doc, "7.1 主体详情", 2)
    add_screenshot(doc, "09-subject-detail.png", "图 11：点击主体节点进入主体详情的入口")
    add_para(
        doc,
        "在画布中点击主体节点，可打开主体详情抽屉。主体详情用于查看主体基础信息、交易概览、连接管理、标签、交易特征和人工连接。",
    )
    add_key_value_table(
        doc,
        [
            ("基础信息", "主体名称、ID、交易卡号、所在画布、类型、标签。"),
            ("交易概要", "首次交易时间、最近交易时间、最近流出时间、流入金额、流出金额、流入笔数、流出笔数、流入对象数、流出对象数。"),
            ("交易特征", "例如双向往来、高频交易、大额主体、多对象流入、多对象流出等。"),
            ("标签管理", "手动添加标签，例如嫌疑账户、上商、商户等。"),
            ("连接管理", "设置线条样式、线条磅数，并可添加“该主体 → 其他主体”或“其他主体 → 该主体”的人工连接。"),
            ("删除主体", "从当前画布删除该主体及其相关连接。"),
        ],
    )

    add_heading(doc, "7.2 线条样式", 2)
    add_screenshot(doc, "10-edge-style-panel.png", "图 12：选中关系线后的线条样式设置")
    add_bullets(
        doc,
        [
            "点击关系线或线条标签后，右侧会显示该线条的金额、笔数、主体方向和时间范围。",
            "可修改线条显示文字、线宽、颜色、箭头模式、线型和日期重算方式。",
            "点击“删除”可从当前画布移除该关系线。",
        ],
    )

    add_heading(doc, "7.3 线条详细数据", 2)
    add_screenshot(doc, "11-edge-detail-modal.png", "图 13：线条详细数据表")
    add_bullets(
        doc,
        [
            "在线条样式面板点击“详细数据”，可查看构成该线条的原始交易明细。",
            "明细表包含交易时间、交易金额、交易方向、交易方、对手方、流水号、摘要和备注等字段。",
            "可在明细弹窗内搜索关键字，快速定位某笔交易。",
            "线条金额和笔数应能与明细表中的金额合计、记录数对应；如不一致，应优先检查字段映射、方向映射和筛选条件。",
        ],
    )

    add_heading(doc, "8. 数据库导入", 1)
    add_para(
        doc,
        "除文件导入外，系统还支持通过数据库连接读取交易数据。数据库导入适合数据已经存放在业务库、审计库或中间库中的场景。数据库导入完成后，后续字段映射、筛选建图、详情查看和导出逻辑与文件导入一致。",
    )
    add_heading(doc, "8.1 连接数据库", 2)
    add_steps(
        doc,
        [
            "打开数据库导入入口。",
            "选择数据库类型，例如 MySQL 或 PostgreSQL。",
            "填写连接名称、主机、端口、数据库名、用户名、密码等信息。",
            "点击“测试连接”，确认连接成功。",
            "保存连接，便于后续重复使用。",
        ],
    )
    add_heading(doc, "8.2 选择数据和导入", 2)
    add_steps(
        doc,
        [
            "选择库、schema 和目标表，也可以使用 SQL 查询方式预览数据。",
            "检查预览数据，确认字段包含交易主体、卡号、金额、时间和方向。",
            "执行自动映射或手动映射字段。",
            "创建导入任务并启动。",
            "等待任务进度完成后，返回图谱页面继续筛选和建图。",
        ],
    )
    add_note(
        doc,
        "数据库安全",
        "数据库写入、更新、删除操作需要数据库账号具备相应权限。执行更新或删除前必须带明确条件，避免误操作影响整表数据。",
        fill="FFF7E6",
    )

    add_heading(doc, "9. 图谱导出", 1)
    add_screenshot(doc, "14-export-menu.png", "图 14：图谱导出格式")
    add_bullets(
        doc,
        [
            "图片：PNG、JPG、WebP、SVG，适合插入报告、PPT 或 Word 文档。",
            "XMind：导出为思维导图结构，适合汇报资金流层级。",
            "Draw.io：导出后可在 diagrams.net 中继续编辑。",
            "GraphML：适合导入图分析工具继续处理。",
            "Mermaid：适合放入 Markdown 或技术文档。",
            "Graphviz DOT：适合用 Graphviz 进行二次布局。",
            "JSON：保留节点、边和样式数据，适合系统间交换。",
            "CSV：导出关系表，适合用 Excel 核对关系金额和笔数。",
            "ZIP：一次性导出图像、关系表和结构化数据。",
        ],
    )
    add_heading(doc, "9.1 导出建议", 2)
    add_bullets(
        doc,
        [
            "汇报材料优先使用 PNG 或 SVG。SVG 可无损放大，但部分旧版软件兼容性较差。",
            "需要人工排版时优先使用 Draw.io。",
            "需要核对金额、笔数、方向时优先使用 CSV 或 ZIP。",
            "导出前先适配画布，确认关键节点没有被侧栏遮挡。",
        ],
    )

    add_heading(doc, "10. 常见问题与核对方法", 1)
    add_heading(doc, "10.1 建图为空", 2)
    add_bullets(
        doc,
        [
            "检查是否已导入来源数据。",
            "检查交易金额、交易时间、收付标志、交易方账户、交易方户名、对手方字段是否正确映射。",
            "清空摘要、备注、流水号、时间范围、方向等筛选条件后重试。",
            "如果按户名筛选无数据，尝试改用卡号筛选；如果按卡号筛选无数据，确认卡号是否在交易方账户或对手方卡号字段中。",
        ],
    )
    add_heading(doc, "10.2 金额或方向不对", 2)
    add_bullets(
        doc,
        [
            "先在线条详细数据中核对原始流水，确认每条关系是否能追溯到原始行。",
            "检查收付标志是否正确映射为“进”或“出”。",
            "检查本方和对手方字段是否反了。",
            "使用 CSV 导出关系表，在 Excel 中按来源主体、目标主体、方向分组核对金额和笔数。",
        ],
    )
    add_heading(doc, "10.3 导入进度或性能问题", 2)
    add_bullets(
        doc,
        [
            "大文件优先使用本机路径导入，避免浏览器上传大文件。",
            "导入过程中不要重复点击导入或刷新页面。",
            "如果进度长时间不动，先等待后端完成当前文件扫描；仍无响应时重启服务后重新导入。",
            "CSV 文件建议使用 UTF-8 编码；Excel 文件建议保留单一清晰表头。",
        ],
    )
    add_heading(doc, "10.4 详情打不开或线条点不到", 2)
    add_bullets(
        doc,
        [
            "先放大画布或点击线条文字标签，避免误点到空白区域。",
            "如果右侧面板正在显示其他设置，先关闭或折叠面板后重试。",
            "锁定布局只影响拖动，不应影响点击详情；如点击无响应，可刷新页面后重新生成图。",
        ],
    )

    add_heading(doc, "附录：推荐文件模板", 1)
    add_para(doc, "推荐导入文件包含以下字段；列名不同也可以，只要在字段映射中对应到正确业务含义即可。")
    fields = [
        "交易方户名",
        "交易方账户",
        "交易方身份证号",
        "交易方标签",
        "交易时间",
        "交易金额",
        "收付标志",
        "交易余额",
        "交易对手账卡号",
        "对手户名",
        "对手身份证号",
        "对手标签",
        "交易流水号",
        "摘要说明",
        "备注",
    ]
    table = doc.add_table(rows=1 + len(fields), cols=2)
    table.style = "Table Grid"
    set_cell_shading(table.cell(0, 0), "D9EAF7")
    set_cell_shading(table.cell(0, 1), "D9EAF7")
    set_cell_text(table.cell(0, 0), "字段", bold=True)
    set_cell_text(table.cell(0, 1), "说明", bold=True)
    descriptions = {
        "交易方户名": "本方主体名称",
        "交易方账户": "本方卡号或账号",
        "交易方身份证号": "本方证件号",
        "交易方标签": "本方标签",
        "交易时间": "交易发生时间",
        "交易金额": "交易金额，必须可解析为数字",
        "收付标志": "进、出或可映射为进/出的方向值",
        "交易余额": "交易后余额，可选",
        "交易对手账卡号": "对手方卡号或账号",
        "对手户名": "对手方名称",
        "对手身份证号": "对手方证件号",
        "对手标签": "对手方标签",
        "交易流水号": "原始流水号，建议保留",
        "摘要说明": "交易摘要，可用于筛选",
        "备注": "备注信息，可用于筛选",
    }
    for idx, field in enumerate(fields, start=1):
        set_cell_text(table.cell(idx, 0), field)
        set_cell_text(table.cell(idx, 1), descriptions[field])

    doc.core_properties.title = "ETL Flow 离线版使用说明"
    doc.core_properties.subject = "ETL Flow offline user manual"
    doc.core_properties.author = "Codex"
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    doc.save(OUTPUT)
    print(str(OUTPUT))


if __name__ == "__main__":
    build_doc()
