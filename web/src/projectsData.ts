import type { IconName } from './Icon.vue'

export type ProjectCategory = '在线应用' | '校园效率' | '桌面软件' | '移动工具'

export type ProjectTheme = 'sage' | 'cobalt' | 'obsidian' | 'sand' | 'aurora'

export type ProjectStatusTone = 'live' | 'oss' | 'local'

export interface ProjectLink {
  label: string
  url: string
  kind: 'site' | 'github' | 'release'
}

export interface ProjectItem {
  id: string
  title: string
  subtitle: string
  category: ProjectCategory
  status: {
    label: string
    tone: ProjectStatusTone
  }
  platform: string
  theme: ProjectTheme
  icon: IconName
  summary: string
  highlights: string[]
  tags: string[]
  primaryAction?: ProjectLink
  secondaryAction?: ProjectLink
  note?: string
}

export const PROJECT_CATEGORIES: readonly ProjectCategory[] = [
  '在线应用',
  '校园效率',
  '桌面软件',
  '移动工具',
]

export const PUBLIC_PROJECTS: readonly ProjectItem[] = [
  {
    id: 'mayuan',
    title: '布谷 · 马原备考通',
    subtitle: '《马克思主义基本原理》备考与机考模拟',
    category: '在线应用',
    status: { label: '在线可用', tone: 'live' },
    platform: 'Web · PWA · 离线单文件',
    theme: 'sage',
    icon: 'book',
    summary: '基于 BUI 2.0 极简黑白界面打造的马原全流程备考与全真机考模拟系统，打开网页即用并支持离线缓存。',
    highlights: [
      '整合三套期末题库共 1,826 题，智能去重至 1,636 题并保留跨库来源标记',
      '覆盖 22 节知识点挖空背诵、24 秒单题配速、Ctrl+K 全局搜题与错题直达考点',
      '内置 30 分钟全真机考模拟、薄弱小节诊断与艾宾浩斯错题复盘，支持 PWA 离线使用',
    ],
    tags: ['TypeScript', 'PWA', 'BUI 2.0'],
    primaryAction: { label: '在线访问', url: 'https://my.buugoo.com', kind: 'site' },
  },
  {
    id: 'xigai',
    title: '布谷 · 习概备考通',
    subtitle: '《习近平新时代中国特色社会主义思想概论》备考系统',
    category: '在线应用',
    status: { label: '在线可用', tone: 'live' },
    platform: 'Web · PWA · 6 位云同步',
    theme: 'cobalt',
    icon: 'sparkle',
    summary: '面向习概课程的离线刷题与全真机考模拟平台，内置精选融合题库与 60 秒阅后即焚跨设备云同步。',
    highlights: [
      '多套公开题库智能合并去重，另设覆盖全教材考点的「集大成·极速精选库」',
      '支持 30 分钟全真机考模拟与双层错题本，通过 30 分钟跨时段巩固门槛防瞬时误移出',
      '支持生成 6 位数字同步码在手机与电脑间迁移做题进度，接收或 60 秒后自动销毁',
    ],
    tags: ['TypeScript', 'PWA', '跨设备同步'],
    primaryAction: { label: '在线访问', url: 'https://xg.buugoo.com', kind: 'site' },
  },
  {
    id: 'zzdd',
    title: '执掌东大（东北大学教务焕新）',
    subtitle: 'Chrome 扩展与 Android 双端教务查询台',
    category: '校园效率',
    status: { label: 'GitHub 开源', tone: 'oss' },
    platform: 'Chrome (MV3) · Android',
    theme: 'obsidian',
    icon: 'grid',
    summary: '为东北大学本科教务系统打造的独立新标签页与移动端客户端，双端共用一套交互与数据解析逻辑。',
    highlights: [
      '个人课表支持分周视图、本地日程与整天调休、PNG 导出，以及全校课表与课程大纲查询',
      '完整成绩与平时/期中/期末分项明细查询，按学号规则自动核算 GPA 并支持新成绩提醒',
      '培养方案进度树与多页 PDF 导出、考务倒计时及纯本地 WebVPN 地址转换工具',
    ],
    tags: ['Manifest V3', 'Android', 'WebView', '开源软件'],
    primaryAction: {
      label: '查看 GitHub',
      url: 'https://github.com/HugehardJiang/zhizhang-dongda',
      kind: 'github',
    },
    secondaryAction: {
      label: '下载发行版',
      url: 'https://github.com/HugehardJiang/zhizhang-dongda/releases',
      kind: 'release',
    },
  },
  {
    id: 'copyroute',
    title: 'CopyRoute',
    subtitle: '路线录制、轨迹编辑与定位沙盒工具',
    category: '移动工具',
    status: { label: 'GitHub 开源', tone: 'oss' },
    platform: 'Android 原生 · iOS Safari 脚本',
    theme: 'sand',
    icon: 'globe',
    summary: '零 GMS 依赖的原生 Android 轨迹录制与定位沙盒应用，同步提供免越狱免签名的 iOS Safari 单文件油猴脚本。',
    highlights: [
      '支持地图实地录制与逐点手绘航点，兼容 GPX、JSON、GeoJSON 与纯文本剪贴板多端互通',
      '内置浏览器自动转换 WGS-84 / GCJ-02 / BD-09 坐标，支持五种循环回放与速度微扰动',
      '提供双向等速平滑切回真实位置、原生打卡点位过滤与 iOS Safari 前台亮屏保护',
    ],
    tags: ['Kotlin', 'Jetpack Compose', 'Userscript', 'MIT 开源'],
    primaryAction: {
      label: '查看 GitHub',
      url: 'https://github.com/HugehardJiang/CopyRoute',
      kind: 'github',
    },
  },
  {
    id: 'fuckburstmode',
    title: 'FuckBurstMode',
    subtitle: '跨平台极速连拍选片器',
    category: '桌面软件',
    status: { label: 'GitHub 开源', tone: 'oss' },
    platform: 'Windows · macOS · Linux',
    theme: 'obsidian',
    icon: 'image',
    summary: '专为体育与活动摄影设计的极速选片工具，将「做决定」与「动文件」彻底拆开，打开 SD 卡全程只读零误删。',
    highlights: [
      '纯 Go 零 CGO 按偏移直抽 ARW / CR2 / CR3 / NEF 内嵌全尺寸预览，RAW+JPG 自动捆绑',
      '按毫秒间隔自动折叠连拍栈，配合 60fps 预测预读管线、1:1 锁定焦点放大与多图同步对比',
      '左手分区快捷键高速刷片，支持仅提取入选、原地安全分流或写入 .xmp 侧车文件',
    ],
    tags: ['Go', 'Wails', 'RAW 解析', 'MIT 开源'],
    primaryAction: {
      label: '查看 GitHub',
      url: 'https://github.com/HugehardJiang/FuckBurstMode',
      kind: 'github',
    },
    secondaryAction: {
      label: '下载发行版',
      url: 'https://github.com/HugehardJiang/FuckBurstMode/releases',
      kind: 'release',
    },
  },
  {
    id: 'colab',
    title: 'Colab 傻瓜工作台（Colab Studio）',
    subtitle: '零命令行 Colab 本地工作台与防烧钱守护',
    category: '桌面软件',
    status: { label: '本地自研', tone: 'local' },
    platform: 'Windows 原生 · FastAPI + React',
    theme: 'aurora',
    icon: 'code',
    summary: '降低 Google Colab 命令行门槛的中文桌面工作台，支持一键跑脚本并自动回传产物，内置双层防超支保护。',
    highlights: [
      '拖入本地 .py / .ipynb 或粘贴链接即可启动大白话算力卡片，跑完自动打包 artifacts.zip 并关机停费',
      '实时账单仪表盘追踪剩余 CU 与燃烧速度，自动抓捕浏览器中未托管的野生实例并告警',
      '云端看门狗加本地熔断守卫双层防护，支持 Windows 原生免 WSL 运行与零费用演示沙盒',
    ],
    tags: ['Python', 'FastAPI', 'React 19', 'TypeScript'],
    note: '暂未公开源代码仓库',
  },
]
