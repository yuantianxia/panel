import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { BookOpen, CalendarClock, ChevronDown, ChevronRight, CircleHelp, Search, ThumbsDown, ThumbsUp } from '../../app/icons'
import { t } from '../../app/i18n'

// 帮助文档页：公开访问（无需登录），布局参照开发者文档站——
// 顶栏 + 文档 Tab 行 + 左侧分组目录 + 正文（锚点小节）+ 右侧「本页目录」与反馈卡。

type Block =
  | { type: 'p'; text: string }
  | { type: 'path'; text: string }
  | { type: 'steps'; items: string[] }
  | { type: 'list'; items: string[] }
  | { type: 'tip'; text: string }

interface DocSection {
  id: string
  title: string
  blocks: Block[]
}

interface DocPage {
  id: string
  tab: string
  group: string
  title: string
  desc: string
  sections: DocSection[]
}

const TABS = ['快速上手', '功能指南', '常见问题', '安全与账号'] as const

const DOCS: DocPage[] = [
  // ───────────────────────── 快速上手 ─────────────────────────
  {
    id: 'intro',
    tab: '快速上手',
    group: '概览',
    title: '云枢面板使用文档',
    desc: '云枢面板（CluPanel）把站点、任务、证书、进程与节点集中到一个 Web 入口，观察、操作、留痕都在同一处完成。本页按「每一步怎么做」的方式讲解全部功能。',
    sections: [
      {
        id: 'intro-ability',
        title: '面板能做什么',
        blocks: [
          { type: 'p', text: '登录面板后，左侧导航按业务分组。日常使用频率最高的是下面几类：' },
          {
            type: 'list',
            items: [
              '站点与服务：网站、域名解析、数据库、软件商店、MC 开服、Docker 容器管理、终端。',
              '虚拟化：LXC 容器、KVM 虚拟机与 Incus 的创建与管理。',
              '系统运维：任务告警、文件管理、进程管理、隧道穿透、节点管理、SSH 管理、安全中心、SSL 证书。',
              '面板：审计日志、通知与存储、用户管理（仅管理员）、系统设置。'
            ]
          }
        ]
      },
      {
        id: 'intro-ui',
        title: '界面布局导览',
        blocks: [
          {
            type: 'steps',
            items: [
              '顶栏：显示当前页面标题与所在分组，右侧是主题切换、通知与账号菜单。',
              '左侧导航：按「站点与服务 / 虚拟化 / 系统运维 / 面板」分组，点击条目进入对应页面。',
              '内容区：顶部是页头（标题 + 描述 + 主操作按钮），下方是筛选区、表格或卡片列表。',
              '合并视图页面（如任务告警、安全中心）通过页内 Tab 切换子功能。'
            ]
          },
          { type: 'tip', text: '所有「新增 / 修改 / 删除」类操作都会记入审计日志，可在「审计日志」页面按方法、路径、用户筛选查证。' }
        ]
      },
      {
        id: 'intro-convention',
        title: '通用操作约定',
        blocks: [
          {
            type: 'list',
            items: [
              '表格右上角的筛选框支持关键字过滤，回车或点击放大镜生效。',
              '删除类操作默认有二次确认；部分删除会先进入回收站（见文件管理）。',
              '查看者（viewer）角色只读，看不到「终端、SSH 管理」等写操作入口。',
              '页面标题旁的刷新按钮用于立即重新拉取数据；仪表盘每 3 秒自动刷新。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'login',
    tab: '快速上手',
    group: '登录面板',
    title: '如何登录面板',
    desc: '支持账号密码登录、APP 扫码登录与第三方账号登录。连续登录失败会触发锁定；全部登录事件可在审计日志中查证。',
    sections: [
      {
        id: 'login-pwd',
        title: '第 1 步：账号密码登录',
        blocks: [
          { type: 'p', text: '使用管理员分配的账号登录：' },
          {
            type: 'steps',
            items: [
              '在「登录面板」页切换到「账号登录」标签（默认选中）。',
              '输入用户名与密码。',
              '在「图形验证码」一栏输入右侧图片中的 4 位字符，不区分大小写；看不清可点击图片换一张。',
              '如果账号启用了两因素验证，再输入手机验证器上的 6 位动态码。',
              '点击「登录」按钮，成功后自动进入仪表盘。'
            ]
          },
          { type: 'tip', text: '密码输错、验证码过期都会以页面顶部红色提示条给出原因，按提示重试即可。' }
        ]
      },
      {
        id: 'login-qr',
        title: '第 2 步（可选）：APP 扫码登录',
        blocks: [
          {
            type: 'steps',
            items: [
              '在登录面板切换到「扫码登录」标签，等待二维码生成。',
              '打开云枢面板 APP，使用「扫一扫」扫描页面二维码。',
              '扫码成功后页面提示「已扫码 · 请在手机上确认」，在手机上点击确认即可登录。',
              '二维码有效期已过时点击「刷新二维码」重新获取。'
            ]
          }
        ]
      },
      {
        id: 'login-oauth',
        title: '第 3 步（可选）：第三方账号登录',
        blocks: [
          {
            type: 'steps',
            items: [
              '若管理员在系统设置中启用了第三方登录（OAuth），登录页底部会出现对应按钮。',
              '点击第三方账号按钮，跳转授权页完成验证。',
              '首次验证成功后需绑定面板账号：输入面板用户名、密码（必要时附两因素码），点击「绑定并登录」。绑定关系会保存，下次直接登录。'
            ]
          }
        ]
      },
      {
        id: 'login-entry',
        title: '安全入口保护',
        blocks: [
          {
            type: 'list',
            items: [
              '启用「安全入口保护」后，必须带入口路径访问才能看到登录页，其他路径一律 404，可显著降低被扫描爆破的概率。',
              '入口路径由管理员在「系统设置 → 安全」中设置，例如 http://服务器IP:端口/panel-x7kq。',
              '忘记入口路径时，可在服务器上执行面板提供的查询命令找回（见常见问题）。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'first-steps',
    tab: '快速上手',
    group: '部署第一步',
    title: '登录后建议先做的 6 件事',
    desc: '按顺序完成下面 6 步，面板就进入日常可用的状态。每一步都标了入口路径。',
    sections: [
      {
        id: 'fs-1',
        title: '第 1 步：巩固账号安全',
        blocks: [
          { type: 'path', text: '面板 → 系统设置 → 账号安全' },
          {
            type: 'steps',
            items: [
              '修改默认密码为强密码。',
              '绑定两因素验证（TOTP），用手机验证器扫码添加。',
              '确认登录保护已开启：连续失败锁定与图形验证码默认启用。'
            ]
          }
        ]
      },
      {
        id: 'fs-2',
        title: '第 2 步：看懂仪表盘',
        blocks: [
          { type: 'path', text: '概览 → 仪表盘' },
          {
            type: 'steps',
            items: [
              '检查 CPU、内存、磁盘、负载等实时指标是否正常（每 3 秒自动刷新）。',
              '查看运行概览与健康状态卡片，留意异常项。',
              '有异常先到「安全中心」和「进程管理」排查。'
            ]
          }
        ]
      },
      {
        id: 'fs-3',
        title: '第 3 步：接入域名解析账户',
        blocks: [
          { type: 'path', text: '站点与服务 → 域名解析' },
          {
            type: 'steps',
            items: [
              '点击「添加账户」，选择云服务商并填入 API 凭据。',
              '授权成功后即可在面板内直接管理该账户下的解析记录。',
              '建议提前接入，后面建站时可自动解析 A 记录。'
            ]
          }
        ]
      },
      {
        id: 'fs-4',
        title: '第 4 步：创建第一个网站并签发 SSL',
        blocks: [
          { type: 'path', text: '站点与服务 → 网站' },
          {
            type: 'steps',
            items: [
              '点击「新建站点」，填写域名、根目录或反向代理目标。',
              '保存后如已接入解析账户，可一键自动添加 A 记录。',
              '在站点详情申请 Let’s Encrypt 免费证书，开启强制 HTTPS。',
              '用浏览器访问域名验证站点可用。'
            ]
          },
          { type: 'tip', text: '证书到期前面板会在仪表盘与 SSL 证书页提示续期，建议同时配置邮件或 Webhook 通知。' }
        ]
      },
      {
        id: 'fs-5',
        title: '第 5 步：配置告警通知',
        blocks: [
          { type: 'path', text: '面板 → 通知与存储' },
          {
            type: 'steps',
            items: [
              '配置 SMTP 发件账户，或添加 IM Webhook（如企业微信、钉钉、飞书机器人）。',
              '点击「发送测试」确认通道可用。',
              '再到「任务告警 → 告警策略」绑定告警规则与通知渠道。'
            ]
          }
        ]
      },
      {
        id: 'fs-6',
        title: '第 6 步：按需创建子账号',
        blocks: [
          { type: 'path', text: '面板 → 用户管理（仅管理员可见）' },
          {
            type: 'steps',
            items: [
              '点击「新建用户」，按职责分配角色：管理员 / 操作员 / 查看者。',
              '把登录地址（含安全入口路径）与账号交给对应成员。',
              '提醒成员首次登录后自行修改密码并绑定两因素验证。'
            ]
          }
        ]
      }
    ]
  },

  // ───────────────────────── 功能指南 ─────────────────────────
  {
    id: 'website',
    tab: '功能指南',
    group: '站点与服务',
    title: '网站管理',
    desc: '管理 Nginx 站点、域名绑定、SSL 与访问日志。',
    sections: [
      {
        id: 'website-create',
        title: '新建站点',
        blocks: [
          { type: 'path', text: '站点与服务 → 网站 → 新建站点' },
          {
            type: 'steps',
            items: [
              '点击「新建站点」，选择站点类型（静态 / PHP / 反向代理）。',
              '填写主域名与根目录；反向代理站点填写上游地址。',
              '按需选择 PHP 版本或调整反代参数，保存后站点自动写入 Nginx 并生效。',
              '在列表中点击站点名称进入详情，可继续绑定更多域名。'
            ]
          }
        ]
      },
      {
        id: 'website-ssl',
        title: '绑定域名与申请 SSL',
        blocks: [
          {
            type: 'steps',
            items: [
              '站点详情 → 「域名」：添加需要绑定的域名；已接入解析账户时可一键自动解析 A 记录。',
              '站点详情 → 「SSL」：选择 Let’s Encrypt 免费签发或上传已有证书；商业证书购买请联系 ssl@hanyuxin.cn。',
              '签发成功后开启「强制 HTTPS」。',
              '证书到期前面板会自动提醒，可在 SSL 证书页统一监控续期。'
            ]
          }
        ]
      },
      {
        id: 'website-log',
        title: '日志与日常操作',
        blocks: [
          {
            type: 'list',
            items: [
              '站点详情 → 「访问日志」：查看实时访问记录，便于排查 4xx/5xx。',
              '列表行内操作：启动 / 停止 / 重启站点；删除站点会二次确认。',
              '配置修改后建议点「重载」验证无误再继续。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'dns',
    tab: '功能指南',
    group: '站点与服务',
    title: '域名解析',
    desc: '多云服务商解析账户与解析记录管理，支持建站自动解析 A 记录。',
    sections: [
      {
        id: 'dns-account',
        title: '添加解析账户',
        blocks: [
          { type: 'path', text: '站点与服务 → 域名解析 → 添加账户' },
          {
            type: 'steps',
            items: [
              '点击「添加账户」，选择服务商（阿里云、腾讯云、Cloudflare 等）。',
              '在服务商控制台创建 API 凭据（AccessKey / Token），粘贴到面板。',
              '保存后面板会拉取账户下的域名列表，确认状态正常。'
            ]
          },
          { type: 'tip', text: 'API 凭据仅用于解析操作，建议在服务商侧使用最小权限子账号密钥。' }
        ]
      },
      {
        id: 'dns-records',
        title: '管理解析记录',
        blocks: [
          {
            type: 'steps',
            items: [
              '选择已接入的账户与域名，进入记录列表。',
              '点击「添加记录」，选择类型（A / AAAA / CNAME / MX / TXT 等）并填写主机记录与值。',
              '保存后记录即时下发到服务商；TTL 按服务商默认值即可。',
              '建站时在「网站」页可直接勾选自动解析，无需手动到这里添加 A 记录。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'databases',
    tab: '功能指南',
    group: '站点与服务',
    title: '数据库',
    desc: 'MySQL / PostgreSQL 连接配置、建库建用户与授权。',
    sections: [
      {
        id: 'db-conn',
        title: '添加数据库连接',
        blocks: [
          { type: 'path', text: '站点与服务 → 数据库 → 添加连接' },
          {
            type: 'steps',
            items: [
              '点击「添加连接」，选择类型 MySQL 或 PostgreSQL。',
              '填写主机地址、端口、管理员账号密码（本机默认 127.0.0.1:3306 / 5432）。',
              '测试连接成功后保存，即可在面板内管理该实例。'
            ]
          }
        ]
      },
      {
        id: 'db-user',
        title: '建库、建用户与授权',
        blocks: [
          {
            type: 'steps',
            items: [
              '在连接详情点击「新建数据库」，填写库名与字符集（一般 utf8mb4）。',
              '点击「新建用户」，设置用户名与强密码。',
              '将用户授权到指定库（读写或全部权限），保存生效。',
              '把连接信息交给应用使用；修改密码后记得同步更新应用配置。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'softstore',
    tab: '功能指南',
    group: '站点与服务',
    title: '软件商店',
    desc: '浏览软件模板、安装多版本运行时，并在统一工作区管理已部署实例与下载来源。',
    sections: [
      {
        id: 'softstore-install',
        title: '安装软件 / 运行时',
        blocks: [
          { type: 'path', text: '站点与服务 → 软件商店' },
          {
            type: 'steps',
            items: [
              '在模板列表中按分类浏览或搜索目标软件（如 Nginx、Node、Redis）。',
              '需要多版本时先在「运行时」中安装指定版本。',
              '点击「安装」，面板自动完成下载与部署；可在实例工作区查看进度。',
              '安装完成后按模板说明启动服务或配置到站点。'
            ]
          }
        ]
      },
      {
        id: 'softstore-manage',
        title: '管理已部署实例',
        blocks: [
          {
            type: 'list',
            items: [
              '「实例工作区」统一展示已部署软件，支持启动 / 停止 / 重启 / 日志 / 卸载。',
              '「下载来源」可切换镜像源，弱网环境建议选择国内加速源。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'mcserver',
    tab: '功能指南',
    group: '站点与服务',
    title: 'MC 开服（Minecraft 服务器）',
    desc: 'Minecraft 开服器：镜像源一键下载服务端核心、自动 Java 环境、进程守护与 Web 控制台，并联动防火墙、计划任务、文件与隧道。',
    sections: [
      {
        id: 'mc-create',
        title: '第 1 步：创建服务器',
        blocks: [
          { type: 'path', text: '站点与服务 → MC 开服 → 创建' },
          {
            type: 'steps',
            items: [
              '点击「创建服务器」，选择服务端核心类型（Paper / Spigot / Vanilla 等）与版本。',
              '从镜像源一键下载核心；面板自动安装匹配的 Java 环境。',
              '设置实例名称与内存上限，等待初始化完成。'
            ]
          }
        ]
      },
      {
        id: 'mc-run',
        title: '第 2 步：配置与启动',
        blocks: [
          {
            type: 'steps',
            items: [
              '在实例详情修改 server.properties（端口、正版验证、最大人数等）。',
              '点击「启动」，进程守护会自动拉起并在异常退出时重启。',
              '开放端口：在「安全中心 → 防火墙」放行服务端口（默认 25565）。',
              '公网访问可配合「隧道穿透」把端口映射出去。'
            ]
          }
        ]
      },
      {
        id: 'mc-console',
        title: '第 3 步：控制台与日常维护',
        blocks: [
          {
            type: 'list',
            items: [
              '「Web 控制台」直接执行服务器命令（如 op、whitelist）。',
              '世界与配置文件可在「文件管理」中直接编辑、备份。',
              '可创建「计划任务」定时备份存档或定时重启。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'dockerstore',
    tab: '功能指南',
    group: '站点与服务',
    title: 'Docker 容器管理',
    desc: '统一管理容器模板、运行状态、镜像、网络、存储卷和 Compose 编排。',
    sections: [
      {
        id: 'docker-deploy',
        title: '用模板部署容器',
        blocks: [
          { type: 'path', text: '站点与服务 → Docker 容器管理 → 模板' },
          {
            type: 'steps',
            items: [
              '在「模板」中选择应用（如 Nginx、MySQL、Redis），点击「部署」。',
              '按表单填写端口映射、挂载目录与环境变量。',
              '提交后容器自动创建并启动，在「容器」列表查看状态。'
            ]
          }
        ]
      },
      {
        id: 'docker-manage',
        title: '容器、镜像与编排',
        blocks: [
          {
            type: 'list',
            items: [
              '「容器」：启动 / 停止 / 重启 / 删除，进入日志与终端排查问题。',
              '「镜像」：拉取、删除镜像，清理无用镜像释放磁盘。',
              '「网络 / 存储卷」：管理自定义网络与数据卷。',
              '「Compose」：粘贴 docker-compose.yml 一键编排多容器应用。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'terminal',
    tab: '功能指南',
    group: '站点与服务',
    title: '终端（Web Shell）',
    desc: '基于登录会话鉴权的 Web 终端，操作全程审计。查看者角色不可见。',
    sections: [
      {
        id: 'terminal-use',
        title: '使用终端',
        blocks: [
          { type: 'path', text: '站点与服务 → 终端' },
          {
            type: 'steps',
            items: [
              '点击进入终端页，会以当前登录账号的权限打开服务器 Shell。',
              '命令执行与输出全程记录审计，可在审计日志中回溯。',
              '用完后直接关闭页面标签即可，会话随登录状态失效。'
            ]
          },
          { type: 'tip', text: '终端权限较高，建议仅在需要时使用；日常操作优先用面板对应功能页完成，可留下结构化审计记录。' }
        ]
      }
    ]
  },
  {
    id: 'virtualization',
    tab: '功能指南',
    group: '虚拟化',
    title: '虚拟机与容器（LXC / KVM / Incus）',
    desc: '环境检测、实例创建与管理、镜像与控制台三个入口。',
    sections: [
      {
        id: 'virt-check',
        title: '第 1 步：环境检测',
        blocks: [
          { type: 'path', text: '虚拟化 → 虚拟机与容器 → 环境检测' },
          {
            type: 'steps',
            items: [
              '首次进入先运行环境检测，确认内核、虚拟化支持与存储池就绪。',
              '未就绪项按页面提示安装或启用（如 KVM 模块、存储池初始化）。'
            ]
          }
        ]
      },
      {
        id: 'virt-create',
        title: '第 2 步：创建 LXC 容器 / KVM 虚拟机',
        blocks: [
          {
            type: 'steps',
            items: [
              '选择「LXC 容器」或「KVM 虚拟机」，点击「创建实例」。',
              '选择系统镜像（可在「镜像」页提前下载）、设置 CPU / 内存 / 磁盘配额。',
              '设置网络（桥接或 NAT）与 root 密码，提交后等待创建完成。',
              '在实例列表对实例执行启动 / 停止 / 重启 / 删除。'
            ]
          }
        ]
      },
      {
        id: 'virt-console',
        title: '第 3 步：控制台与 Incus',
        blocks: [
          {
            type: 'list',
            items: [
              '运行中的实例可打开「控制台」直接操作（LXC 为 Shell，KVM 为串口/VNC 控制台）。',
              '「Incus」入口提供集群化容器管理，用法与 LXC 相同。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'tasks',
    tab: '功能指南',
    group: '系统运维',
    title: '任务告警（计划任务与告警策略）',
    desc: '计划任务调度与告警策略，合并视图按 Tab 切换。',
    sections: [
      {
        id: 'tasks-cron',
        title: '计划任务',
        blocks: [
          { type: 'path', text: '系统运维 → 任务告警 → 计划任务 Tab' },
          {
            type: 'steps',
            items: [
              '点击「新建任务」，选择任务类型（Shell 脚本、备份、重启服务等）。',
              '设置执行周期（支持 Cron 表达式或可视化周期）。',
              '保存后可在列表中手动「执行一次」验证，查看执行日志确认成功。',
              '定时备份网站 / 数据库 / MC 存档都可以用这里完成。'
            ]
          }
        ]
      },
      {
        id: 'tasks-alert',
        title: '告警策略',
        blocks: [
          {
            type: 'steps',
            items: [
              '切换到「告警策略」Tab，点击「新建策略」。',
              '选择监控项（CPU / 内存 / 磁盘 / 证书到期 / 服务状态等）与阈值。',
              '绑定通知渠道（先在「通知与存储」配置好 SMTP 或 Webhook）。',
              '触发告警后可在列表查看触发记录与时间。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'files',
    tab: '功能指南',
    group: '系统运维',
    title: '文件管理',
    desc: '浏览、编辑、上传下载、压缩解压与回收站删除。',
    sections: [
      {
        id: 'files-browse',
        title: '浏览与编辑',
        blocks: [
          { type: 'path', text: '系统运维 → 文件管理' },
          {
            type: 'steps',
            items: [
              '从根目录或常用路径进入，双击文件夹进入下一级，面包屑可快速返回。',
              '点击文本文件「编辑」，在在线编辑器中修改并保存。',
              '右键或行内菜单提供重命名、复制、移动、权限（chmod/chown）调整。'
            ]
          }
        ]
      },
      {
        id: 'files-upload',
        title: '上传下载与压缩解压',
        blocks: [
          {
            type: 'list',
            items: [
              '「上传」支持多文件与拖拽；大文件建议先压缩再上传。',
              '选中文件 / 文件夹后可「下载」，也可整体打包下载。',
              '「压缩 / 解压」支持 zip、tar.gz 等常见格式，解压目标可选当前目录或指定目录。'
            ]
          }
        ]
      },
      {
        id: 'files-trash',
        title: '删除与回收站',
        blocks: [
          {
            type: 'steps',
            items: [
              '删除文件默认进入「回收站」，可随时还原。',
              '回收站中「彻底删除」才会真正释放磁盘空间。',
              '重要数据建议配合计划任务定期备份到对象存储（见通知与存储）。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'proc',
    tab: '功能指南',
    group: '系统运维',
    title: '进程管理',
    desc: '进程与 systemd 服务的实时状态和控制。',
    sections: [
      {
        id: 'proc-use',
        title: '查看与控制',
        blocks: [
          { type: 'path', text: '系统运维 → 进程管理' },
          {
            type: 'steps',
            items: [
              '列表展示进程 PID、CPU / 内存占用与运行状态，可按名称搜索。',
              'systemd 服务单独分组，显示 active / enabled 状态。',
              '对进程或服务执行启动 / 停止 / 重启；关键系统服务操作会二次确认。',
              '异常占用高时结合「终端」或「审计日志」定位来源。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'tunnel',
    tab: '功能指南',
    group: '系统运维',
    title: '隧道穿透',
    desc: 'ReTunnel 专属管理（一键安装 / 配置校验 / 重启），兼容接管 FRP 等第三方穿透工具。',
    sections: [
      {
        id: 'tunnel-retunnel',
        title: 'ReTunnel 一键安装',
        blocks: [
          { type: 'path', text: '系统运维 → 隧道穿透' },
          {
            type: 'steps',
            items: [
              '无公网 IP 或端口未开放时，用隧道把内网服务映射到公网。',
              '点击「一键安装」部署 ReTunnel 客户端，填写令牌与映射规则。',
              '「配置校验」检查语法与连通性，通过后「重启」生效。',
              '用分配的公网地址访问内网服务（如 MC 服务器、管理后台）。'
            ]
          }
        ]
      },
      {
        id: 'tunnel-frp',
        title: '接管第三方穿透（FRP 等）',
        blocks: [
          {
            type: 'list',
            items: [
              '已手工安装的 FRP 等工具可在此页面接管，由面板统一启停与监控。',
              '接管后修改配置仍以工具自身语法为准，保存前先用「配置校验」检查。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'nodes',
    tab: '功能指南',
    group: '系统运维',
    title: '节点管理',
    desc: 'Agent 反连接入、远程指标与命令执行，把多台服务器统一纳入面板。',
    sections: [
      {
        id: 'nodes-add',
        title: '第 1 步：接入节点（Agent 反连）',
        blocks: [
          { type: 'path', text: '系统运维 → 节点管理 → 添加节点' },
          {
            type: 'steps',
            items: [
              '点击「添加节点」，面板生成一条 Agent 安装命令。',
              '登录目标服务器，粘贴执行安装命令；Agent 主动反连面板，无需在目标机开入站端口。',
              '节点上线后列表显示在线状态与系统信息。'
            ]
          }
        ]
      },
      {
        id: 'nodes-use',
        title: '第 2 步：远程指标与命令',
        blocks: [
          {
            type: 'steps',
            items: [
              '点击节点进入详情，查看远程 CPU / 内存 / 磁盘等指标。',
              '可对节点执行远程命令，结果回传到面板。',
              '离线节点先检查目标机能否访问面板地址与端口。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'ssh',
    tab: '功能指南',
    group: '系统运维',
    title: 'SSH 管理',
    desc: '管理面板所在服务器的 SSH：修改本机登录密码、部署密钥、密码/密钥认证切换（防自锁）。',
    sections: [
      {
        id: 'ssh-passwd',
        title: '修改本机密码 / 部署密钥',
        blocks: [
          { type: 'path', text: '系统运维 → SSH 管理' },
          {
            type: 'steps',
            items: [
              '「修改密码」：输入新密码提交，面板会同步更新系统登录密码。',
              '「部署密钥」：粘贴或自动生成公钥写入 authorized_keys，之后即可密钥登录。',
              '「生成连接配置」：一键生成 SSH 客户端配置片段，复制到本机 ~/.ssh/config 使用。'
            ]
          }
        ]
      },
      {
        id: 'ssh-auth',
        title: '认证方式切换（防自锁）',
        blocks: [
          {
            type: 'steps',
            items: [
              '切换到「仅密钥认证」前，先用密钥成功登录一次验证可用。',
              '面板在切换时内置防自锁保护：检测到密钥不可用会拒绝切换。',
              '需要回退时在面板切回「密码 + 密钥」，或通过终端恢复 sshd 配置。'
            ]
          },
          { type: 'tip', text: '切换认证方式属于高危操作，操作记录同样写入审计日志。' }
        ]
      }
    ]
  },
  {
    id: 'security',
    tab: '功能指南',
    group: '系统运维',
    title: '安全中心',
    desc: '防火墙规则与系统安全盘点，合并视图按 Tab 切换。',
    sections: [
      {
        id: 'security-fw',
        title: '防火墙规则',
        blocks: [
          { type: 'path', text: '系统运维 → 安全中心 → 防火墙 Tab' },
          {
            type: 'steps',
            items: [
              '查看当前放行端口列表；新建站点 / MC 开服后按需放行对应端口。',
              '点击「添加规则」，填写端口 / 协议 / 来源限制并保存。',
              '不用的端口及时关闭，只保留 SSH、面板入口与业务端口。'
            ]
          }
        ]
      },
      {
        id: 'security-audit',
        title: '安全盘点',
        blocks: [
          {
            type: 'steps',
            items: [
              '切换到「安全盘点」Tab，运行全面检查。',
              '按检查项逐条处理：弱口令、异常端口、过期证书、未授权访问等。',
              '处理后重新检查，确认风险项清零或已接受。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'certs',
    tab: '功能指南',
    group: '系统运维',
    title: 'SSL 证书',
    desc: '证书上传、Let’s Encrypt 免费签发与到期续期监控；商业证书购买请联系 ssl@hanyuxin.cn。',
    sections: [
      {
        id: 'certs-issue',
        title: '签发与上传',
        blocks: [
          { type: 'path', text: '系统运维 → SSL 证书' },
          {
            type: 'steps',
            items: [
              '点击「申请证书」，选择域名与验证方式（DNS / HTTP）。',
              'DNS 验证要求已接入对应解析账户，可自动添加 TXT 记录完成验证。',
              '已有商业证书时用「上传证书」粘贴证书与私钥。',
              '商业证书购买请联系 ssl@hanyuxin.cn。'
            ]
          }
        ]
      },
      {
        id: 'certs-renew',
        title: '到期监控与续期',
        blocks: [
          {
            type: 'list',
            items: [
              '证书列表按到期时间排序，30 天内到期会高亮提醒。',
              'Let’s Encrypt 证书支持自动续期，保持面板在线即可。',
              '配合「告警策略」的证书到期项，可提前通过邮件 / Webhook 提醒。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'audit',
    tab: '功能指南',
    group: '面板',
    title: '审计日志',
    desc: '全局写操作与登录事件留痕，支持方法 / 路径 / 用户筛选与 CSV 导出。',
    sections: [
      {
        id: 'audit-use',
        title: '查看与导出',
        blocks: [
          { type: 'path', text: '面板 → 审计日志' },
          {
            type: 'steps',
            items: [
              '列表默认按时间倒序展示全部写操作与登录事件。',
              '用筛选器按请求方法、路径、操作用户、时间范围过滤。',
              '点击单条记录可查看详情（参数、来源 IP、结果）。',
              '点击「导出 CSV」下载留档，用于合规检查。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'notify',
    tab: '功能指南',
    group: '面板',
    title: '通知与存储',
    desc: 'SMTP、IM Webhook 与 S3 兼容对象存储配置。',
    sections: [
      {
        id: 'notify-smtp',
        title: 'SMTP 邮件通知',
        blocks: [
          { type: 'path', text: '面板 → 通知与存储 → SMTP' },
          {
            type: 'steps',
            items: [
              '填写 SMTP 服务器、端口、发件账号与授权码。',
              '填写收件人并点击「发送测试」，收到邮件即配置成功。',
              '保存后告警策略、证书到期提醒都会使用该通道。'
            ]
          }
        ]
      },
      {
        id: 'notify-webhook-s3',
        title: 'IM Webhook 与对象存储',
        blocks: [
          {
            type: 'steps',
            items: [
              '「IM Webhook」：粘贴企业微信 / 钉钉 / 飞书机器人地址，发送测试消息验证。',
              '「对象存储」：配置 S3 兼容存储（Endpoint、桶、密钥），测试连通。',
              '备份任务（计划任务）可选择把备份文件上传到对象存储异地保存。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'users',
    tab: '功能指南',
    group: '面板',
    title: '用户管理（仅管理员）',
    desc: '三角色 RBAC、禁用与密码重置，含防自锁保护。',
    sections: [
      {
        id: 'users-role',
        title: '角色说明',
        blocks: [
          {
            type: 'list',
            items: [
              '管理员（admin）：全部权限，含用户管理。',
              '操作员（operator）：可执行日常操作，无用户管理；可使用终端、SSH 管理。',
              '查看者（viewer）：只读，不显示写操作入口，也看不到终端与 SSH 管理。'
            ]
          }
        ]
      },
      {
        id: 'users-cud',
        title: '创建、禁用与重置',
        blocks: [
          {
            type: 'steps',
            items: [
              '点击「新建用户」，填写用户名、初始密码并分配角色。',
              '人员离岗时点击「禁用」，账号立即无法登录（会话同时失效）。',
              '忘记密码由管理员「重置密码」，新密码下发后提醒本人立即修改并绑定两因素验证。',
              '面板内置防自锁：无法禁用或降级最后一个可用管理员。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'setting',
    tab: '功能指南',
    group: '面板',
    title: '系统设置',
    desc: '集中配置外观导航、账号安全、API 与 MCP、应用集成、网络证书与面板维护。',
    sections: [
      {
        id: 'setting-appearance',
        title: '外观与导航',
        blocks: [
          {
            type: 'list',
            items: [
              '切换深浅色主题、更换品牌名称与 Logo。',
              '按需隐藏侧边栏功能入口（隐藏只影响显示，不改权限）。'
            ]
          }
        ]
      },
      {
        id: 'setting-security',
        title: '账号与安全',
        blocks: [
          {
            type: 'steps',
            items: [
              '修改当前账号密码、绑定 / 更换两因素验证。',
              '设置或更新「安全入口」路径，启用后登录页必须带入口路径访问。',
              '配置登录失败锁定策略（次数与锁定时长）。'
            ]
          }
        ]
      },
      {
        id: 'setting-api',
        title: 'API 与 MCP / 应用集成',
        blocks: [
          {
            type: 'steps',
            items: [
              '「API」：创建 API 凭据供自动化脚本调用，不用时及时吊销。',
              '「MCP」：生成接入配置，把面板接入支持 MCP 的 AI 客户端。',
              '「应用集成」：配置第三方 OAuth 登录等集成项。'
            ]
          }
        ]
      },
      {
        id: 'setting-maintain',
        title: '网络证书与面板维护',
        blocks: [
          {
            type: 'list',
            items: [
              '配置面板自身访问证书与监听端口。',
              '面板维护：检查更新、备份 / 恢复面板配置、重启面板服务。',
              '大版本升级前建议先在「文件管理」或对象存储留一份面板配置备份。'
            ]
          }
        ]
      }
    ]
  },

  // ───────────────────────── 常见问题 ─────────────────────────
  {
    id: 'faq-login',
    tab: '常见问题',
    group: '登录问题',
    title: '登录不上怎么办',
    desc: '按提示排查登录失败、账号锁定、忘记密码与安全入口 404。',
    sections: [
      {
        id: 'faq-login-captcha',
        title: '图形验证码 / 两因素码不对',
        blocks: [
          {
            type: 'list',
            items: [
              '验证码不区分大小写；看不清点击图片换一张再输入。',
              '两因素码以手机验证器当前 6 位为准，倒计时快结束时等下一轮再输。',
              '手机时间不准会导致 TOTP 校验失败，校准系统时间后重试。'
            ]
          }
        ]
      },
      {
        id: 'faq-login-lock',
        title: '提示账号被锁定',
        blocks: [
          {
            type: 'steps',
            items: [
              '连续登录失败达到阈值会触发锁定，等待锁定期结束再试。',
              '管理员可在「用户管理」查看账号状态；必要时由管理员重置密码。',
              '登录事件均记录在「审计日志」，可核实失败来源 IP。'
            ]
          }
        ]
      },
      {
        id: 'faq-login-entry',
        title: '打开面板是 404（安全入口）',
        blocks: [
          {
            type: 'steps',
            items: [
              '确认访问地址带上了安全入口路径，例如 http://IP:端口/panel-xxxx。',
              '忘记入口路径时，在服务器上执行面板命令行工具查询入口配置。',
              '管理员也可通过「系统设置 → 账号安全」临时关闭安全入口保护。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'faq-site',
    tab: '常见问题',
    group: '访问问题',
    title: '网站打不开排查',
    desc: '按解析 → 站点状态 → 防火墙 → 日志的顺序排查。',
    sections: [
      {
        id: 'faq-site-steps',
        title: '排查步骤',
        blocks: [
          {
            type: 'steps',
            items: [
              '「域名解析」：确认域名有指向本服务器的 A 记录，且已生效（ping 验证）。',
              '「网站」：确认站点处于运行状态，域名已绑定到该站点。',
              '「安全中心 → 防火墙」：确认 80 / 443 端口已放行；云服务器还要检查云厂商安全组。',
              '「网站 → 访问日志」：查看请求是否到达、返回码是多少；5xx 结合站点错误日志定位。',
              '仍不通时用「终端」测试本机 curl，区分是服务器问题还是链路问题。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'faq-cert',
    tab: '常见问题',
    group: '访问问题',
    title: 'SSL 证书签发失败排查',
    desc: '多为域名解析未生效或 80 端口被占用导致。',
    sections: [
      {
        id: 'faq-cert-steps',
        title: '排查步骤',
        blocks: [
          {
            type: 'steps',
            items: [
              '确认域名解析已生效（HTTP 验证要求域名能访问到本服务器 80 端口）。',
              'DNS 验证方式确认 TXT 记录已下发，等待 1-2 分钟再重试。',
              '检查防火墙与云安全组是否放行 80 / 443。',
              'Let’s Encrypt 有频率限制，短时间内多次失败请等待后再试。',
              '仍失败时先「上传证书」临时顶上，再排查签发链路。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'faq-2fa',
    tab: '常见问题',
    group: '账号问题',
    title: '两因素验证（2FA）问题',
    desc: '换手机、时间不同步导致验证码失效的处理方式。',
    sections: [
      {
        id: 'faq-2fa-steps',
        title: '处理方式',
        blocks: [
          {
            type: 'list',
            items: [
              '验证码一直错误：校准手机系统时间（TOTP 基于时间）。',
              '更换手机：先用旧设备关闭 2FA，再在新设备重新绑定；旧设备丢失时由管理员协助重置。',
              '绑定成功的账号建议在「系统设置 → 账号安全」保存恢复码。'
            ]
          }
        ]
      }
    ]
  },

  // ───────────────────────── 安全与账号 ─────────────────────────
  {
    id: 'sec-model',
    tab: '安全与账号',
    group: '安全机制',
    title: '安全机制总览',
    desc: '面板默认开启的安全能力与使用建议。',
    sections: [
      {
        id: 'sec-list',
        title: '默认开启的保护',
        blocks: [
          {
            type: 'list',
            items: [
              '安全入口保护：登录页必须带入口路径访问，其他路径 404，防扫描爆破。',
              '登录保护：图形验证码 + 连续失败锁定，登录事件全部留痕。',
              '会话鉴权：登录态由服务端会话控制，退出或禁用账号即失效。',
              '全量审计：所有写操作（增删改）与登录事件记录在审计日志，可按用户 / 方法 / 路径筛选并导出 CSV。',
              '防自锁设计：认证方式切换、最后一个管理员等高危操作有保护，避免把自己锁在门外。'
            ]
          },
          { type: 'tip', text: '建议：管理员绑定 2FA、定期查看审计日志、业务端口最小化放行。' }
        ]
      }
    ]
  },
  {
    id: 'sec-roles',
    tab: '安全与账号',
    group: '安全机制',
    title: '角色与权限（RBAC）',
    desc: '三种角色对应三种使用边界，按最小权限分配。',
    sections: [
      {
        id: 'sec-roles-list',
        title: '权限边界',
        blocks: [
          {
            type: 'list',
            items: [
              '管理员：面板全部功能，含用户管理与系统设置。',
              '操作员：日常运维操作（站点、文件、任务、终端、SSH 管理等），无用户管理。',
              '查看者：只读观察，写操作入口与终端、SSH 管理均不可见。',
              '所有角色的写操作都会进入审计日志，权限分配同样可追溯。'
            ]
          }
        ]
      }
    ]
  },
  {
    id: 'sec-api',
    tab: '安全与账号',
    group: 'API 安全',
    title: 'API 与 MCP 安全使用',
    desc: '自动化接入的凭据管理与注意事项。',
    sections: [
      {
        id: 'sec-api-steps',
        title: '安全使用要点',
        blocks: [
          {
            type: 'steps',
            items: [
              '在「系统设置 → API」创建专用凭据，不要复用个人登录密码。',
              '按需授权范围，凭据只下发给可信的脚本与设备。',
              '定期轮换；不再使用时立即吊销。',
              'MCP 接入的 AI 客户端同样使用独立凭据，操作全部进入审计日志，可随时回溯。'
            ]
          }
        ]
      }
    ]
  }
]

const CHIP = 'flex items-center gap-1.5 rounded-full border border-separator bg-surface px-3 py-1 text-xs text-muted'

export default function HelpPage() {
  const [tab, setTab] = useState<string>(TABS[0])
  const [activeId, setActiveId] = useState<string>('intro')
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
  const [query, setQuery] = useState('')
  const [feedback, setFeedback] = useState<'yes' | 'no' | null>(null)
  const [activeSection, setActiveSection] = useState<string>('')

  const active = useMemo(() => DOCS.find((d) => d.id === activeId) ?? DOCS[0], [activeId])
  const pagesInTab = useMemo(() => DOCS.filter((d) => d.tab === tab), [tab])

  // 分组目录：保持文档数组顺序，按 group 归并
  const groups = useMemo(() => {
    const map = new Map<string, DocPage[]>()
    for (const page of pagesInTab) {
      const list = map.get(page.group) ?? []
      list.push(page)
      map.set(page.group, list)
    }
    return [...map.entries()]
  }, [pagesInTab])

  // 全文搜索：命中标题 / 小节标题 / 正文，跨 Tab 返回扁平结果
  const searchResults = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return null
    return DOCS.filter((d) =>
      d.title.toLowerCase().includes(q) ||
      d.desc.toLowerCase().includes(q) ||
      d.sections.some((s) => s.title.toLowerCase().includes(q) || s.blocks.some((b) => 'text' in b && b.text.toLowerCase().includes(q)))
    )
  }, [query])

  // 上一篇 / 下一篇：当前 Tab 内的文档顺序
  const pageIndex = pagesInTab.findIndex((d) => d.id === active.id)
  const prev = pageIndex > 0 ? pagesInTab[pageIndex - 1] : null
  const next = pageIndex >= 0 && pageIndex < pagesInTab.length - 1 ? pagesInTab[pageIndex + 1] : null

  // 右侧目录滚动高亮：取视口上方最近的小节标题
  useEffect(() => {
    const onScroll = () => {
      let current = active.sections[0]?.id ?? ''
      for (const section of active.sections) {
        const el = document.getElementById(section.id)
        if (el && el.getBoundingClientRect().top <= 180) current = section.id
      }
      setActiveSection(current)
    }
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [active])

  function openDoc(page: DocPage) {
    setActiveId(page.id)
    setTab(page.tab)
    setFeedback(null)
    window.scrollTo({ top: 0 })
  }

  function toggleGroup(group: string) {
    setCollapsed((prevSet) => {
      const nextSet = new Set(prevSet)
      if (nextSet.has(group)) nextSet.delete(group)
      else nextSet.add(group)
      return nextSet
    })
  }

  function scrollToSection(id: string) {
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  const updatedAt = '2026.12.16'

  return (
    <div className="min-h-screen bg-surface-secondary">
      {/* 顶栏 */}
      <header className="sticky top-0 z-20 border-b border-separator bg-surface/95 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
          <div className="flex items-center gap-2.5">
            <span className="grid size-8 place-items-center rounded-lg bg-gradient-to-br from-accent to-accent/70 text-sm font-bold text-accent-foreground shadow-sm">枢</span>
            <span className="text-base font-semibold">云枢面板</span>
            <span className="rounded-full bg-accent/10 px-2.5 py-0.5 text-xs font-medium text-accent">{t('使用文档')}</span>
          </div>
          <Link
            to="/login"
            className="rounded-md bg-accent px-3.5 py-1.5 text-sm font-medium text-accent-foreground transition-opacity hover:opacity-85"
          >
            {t('返回登录')}
          </Link>
        </div>
        {/* 文档 Tab 行：胶囊样式 */}
        <div className="border-t border-separator">
          <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
            <nav className="flex items-center gap-1.5 overflow-x-auto py-2.5">
              {TABS.map((item) => (
                <button
                  key={item}
                  type="button"
                  onClick={() => { setTab(item); const first = DOCS.find((d) => d.tab === item); if (first) setActiveId(first.id); window.scrollTo({ top: 0 }) }}
                  className={`rounded-full px-3.5 py-1.5 text-sm whitespace-nowrap transition-colors ${
                    tab === item ? 'bg-accent/10 font-medium text-accent' : 'text-muted hover:bg-surface-secondary hover:text-foreground'
                  }`}
                >
                  {item}
                </button>
              ))}
            </nav>
            <span className="hidden shrink-0 items-center gap-1 text-xs text-muted sm:flex">
              <CircleHelp className="size-3.5" />
              {t('每一步怎么用，都在这里')}
            </span>
          </div>
        </div>
      </header>

      {/* 主体三栏 */}
      <div className="mx-auto grid max-w-7xl grid-cols-1 gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[250px_minmax(0,1fr)] xl:grid-cols-[250px_minmax(0,1fr)_220px]">
        {/* 左侧目录 + 搜索 */}
        <aside className="hidden lg:block">
          <div className="sticky top-[104px] flex max-h-[calc(100vh-128px)] flex-col rounded-2xl border border-separator bg-surface p-3">
            <div className="relative">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted" />
              <input
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder={t('搜索文档…')}
                className="h-9 w-full rounded-lg border border-separator bg-surface-secondary pl-8 pr-3 text-sm outline-none transition-colors placeholder:text-muted focus:border-accent"
              />
            </div>
            <div className="mt-3 flex-1 overflow-y-auto pr-1">
              {searchResults ? (
                searchResults.length ? (
                  <ul className="flex flex-col gap-1">
                    {searchResults.map((page) => (
                      <li key={page.id}>
                        <button
                          type="button"
                          onClick={() => { openDoc(page); setQuery('') }}
                          className="w-full rounded-lg px-3 py-2 text-left transition-colors hover:bg-surface-secondary"
                        >
                          <div className="truncate text-sm font-medium">{page.title}</div>
                          <div className="mt-0.5 text-xs text-muted">{page.tab} · {page.group}</div>
                        </button>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="px-3 py-6 text-center text-sm text-muted">{t('没有匹配的文档')}</p>
                )
              ) : (
                groups.map(([group, pages]) => (
                  <div key={group} className="mb-2">
                    <button
                      type="button"
                      onClick={() => toggleGroup(group)}
                      className="flex w-full items-center justify-between rounded-lg px-2 py-2 text-xs font-semibold tracking-wide text-muted transition-colors hover:text-foreground"
                    >
                      {group}
                      <ChevronDown className={`size-3.5 transition-transform ${collapsed.has(group) ? '-rotate-90' : ''}`} />
                    </button>
                    {!collapsed.has(group) ? (
                      <ul className="flex flex-col gap-0.5 pl-1">
                        {pages.map((page) => (
                          <li key={page.id}>
                            <button
                              type="button"
                              onClick={() => openDoc(page)}
                              className={`w-full truncate rounded-lg px-3 py-2 text-left text-sm transition-colors ${
                                page.id === activeId ? 'bg-accent/10 font-medium text-accent' : 'text-muted hover:bg-surface-secondary hover:text-foreground'
                              }`}
                            >
                              {page.title}
                            </button>
                          </li>
                        ))}
                      </ul>
                    ) : null}
                  </div>
                ))
              )}
            </div>
          </div>
        </aside>

        {/* 正文 */}
        <article className="min-w-0">
          {/* Hero 区 */}
          <div className="rounded-2xl border border-separator bg-gradient-to-br from-accent/10 via-surface to-surface p-6 sm:p-8">
            <div className="flex items-center gap-1.5 text-xs font-medium text-accent">
              <BookOpen className="size-3.5" />
              {active.tab} · {active.group}
            </div>
            <h1 className="mt-2.5 text-2xl font-bold tracking-tight sm:text-3xl">{active.title}</h1>
            <p className="mt-3 max-w-2xl text-sm leading-7 text-muted">{active.desc}</p>
            <div className="mt-5 flex flex-wrap items-center gap-2">
              <span className={CHIP}><CalendarClock className="size-3.5" />更新时间 {updatedAt}</span>
              <span className={CHIP}>文档版本 v1.0</span>
              <span className={CHIP}>适用 CluPanel 全部角色</span>
            </div>
          </div>

          <div className="mt-6 flex flex-col gap-5">
            {active.sections.map((section) => (
              <section key={section.id} id={section.id} className="scroll-mt-32 rounded-2xl border border-separator bg-surface p-6 sm:p-7">
                <h2 className="flex items-center gap-2.5 text-lg font-semibold">
                  <span className="h-4 w-1 rounded-full bg-accent" />
                  {section.title}
                </h2>
                <div className="mt-4 flex flex-col gap-4">
                  {section.blocks.map((block, index) => {
                    if (block.type === 'p') {
                      return <p key={index} className="text-sm leading-7">{block.text}</p>
                    }
                    if (block.type === 'path') {
                      const parts = block.text.split('→').map((part) => part.trim()).filter(Boolean)
                      return (
                        <div key={index} className="inline-flex flex-wrap items-center gap-1.5 rounded-lg bg-surface-secondary px-3 py-2">
                          <span className="text-xs text-muted">{t('入口路径')}</span>
                          {parts.map((part, i) => (
                            <span key={i} className="flex items-center gap-1.5">
                              {i > 0 ? <ChevronRight className="size-3 text-muted" /> : null}
                              <span className="rounded-md border border-separator bg-surface px-2 py-0.5 text-xs font-medium">{part}</span>
                            </span>
                          ))}
                        </div>
                      )
                    }
                    if (block.type === 'steps') {
                      return (
                        <ol key={index} className="flex flex-col">
                          {block.items.map((item, i) => (
                            <li key={i} className="flex gap-3">
                              <div className="flex flex-col items-center">
                                <span className="grid size-6 shrink-0 place-items-center rounded-full bg-accent text-xs font-bold text-accent-foreground">{i + 1}</span>
                                {i < block.items.length - 1 ? <span className="my-1 w-px flex-1 bg-separator" /> : null}
                              </div>
                              <p className="pb-4 text-sm leading-7">{item}</p>
                            </li>
                          ))}
                        </ol>
                      )
                    }
                    if (block.type === 'list') {
                      return (
                        <ul key={index} className="flex flex-col gap-2">
                          {block.items.map((item, i) => (
                            <li key={i} className="flex gap-2.5 text-sm leading-7">
                              <span className="mt-3 size-1.5 shrink-0 rounded-full bg-accent/50" />
                              <span>{item}</span>
                            </li>
                          ))}
                        </ul>
                      )
                    }
                    return (
                      <div key={index} className="flex gap-2.5 rounded-xl border border-accent/30 bg-accent/5 px-4 py-3">
                        <CircleHelp className="mt-0.5 size-4 shrink-0 text-accent" />
                        <p className="text-sm leading-7">{block.text}</p>
                      </div>
                    )
                  })}
                </div>
              </section>
            ))}
          </div>

          {/* 上一篇 / 下一篇 */}
          {prev || next ? (
            <div className="mt-8 grid gap-3 sm:grid-cols-2">
              {prev ? (
                <button
                  type="button"
                  onClick={() => openDoc(prev)}
                  className="rounded-2xl border border-separator bg-surface p-4 text-left transition-colors hover:border-accent"
                >
                  <div className="text-xs text-muted">{t('上一篇')}</div>
                  <div className="mt-1 text-sm font-medium">{prev.title}</div>
                </button>
              ) : <span />}
              {next ? (
                <button
                  type="button"
                  onClick={() => openDoc(next)}
                  className="rounded-2xl border border-separator bg-surface p-4 text-right transition-colors hover:border-accent"
                >
                  <div className="text-xs text-muted">{t('下一篇')}</div>
                  <div className="mt-1 text-sm font-medium">{next.title}</div>
                </button>
              ) : null}
            </div>
          ) : null}

          {/* 移动端本页目录（窄屏无右栏） */}
          <nav className="mt-6 rounded-2xl border border-separator bg-surface p-4 xl:hidden">
            <div className="text-sm font-semibold">{t('本页目录')}</div>
            <ul className="mt-2 flex flex-col gap-1">
              {active.sections.map((section) => (
                <li key={section.id}>
                  <button type="button" onClick={() => scrollToSection(section.id)} className="text-sm text-muted hover:text-accent">
                    {section.title}
                  </button>
                </li>
              ))}
            </ul>
          </nav>
        </article>

        {/* 右侧锚点 + 反馈 */}
        <aside className="hidden xl:block">
          <div className="sticky top-[104px] flex flex-col gap-4">
            <div className="rounded-2xl border border-separator bg-surface p-4">
              <div className="text-sm font-semibold">{t('本页目录')}</div>
              <ul className="mt-3 flex flex-col">
                {active.sections.map((section) => {
                  const on = section.id === activeSection
                  return (
                    <li key={section.id}>
                      <button
                        type="button"
                        onClick={() => scrollToSection(section.id)}
                        className={`border-l-2 py-1.5 pl-3 text-left text-sm transition-colors ${
                          on ? 'border-accent font-medium text-accent' : 'border-transparent text-muted hover:text-foreground'
                        }`}
                      >
                        {section.title}
                      </button>
                    </li>
                  )
                })}
              </ul>
            </div>
            <div className="rounded-2xl border border-separator bg-surface p-4">
              <div className="text-sm font-semibold">{t('文档是否有帮助')}</div>
              {feedback ? (
                <p className="mt-2.5 flex items-center gap-1.5 text-sm text-muted">
                  <ThumbsUp className={`size-4 ${feedback === 'yes' ? 'text-accent' : 'text-muted'}`} />
                  {feedback === 'yes' ? '感谢反馈！' : '已收到反馈，我们会持续改进文档。'}
                </p>
              ) : (
                <div className="mt-3 flex gap-2">
                  <button
                    type="button"
                    onClick={() => setFeedback('yes')}
                    aria-label={t('有帮助')}
                    className="flex flex-1 items-center justify-center gap-1.5 rounded-lg border border-separator py-2 text-sm transition-colors hover:border-accent hover:text-accent"
                  >
                    <ThumbsUp className="size-4" />
                    是
                  </button>
                  <button
                    type="button"
                    onClick={() => setFeedback('no')}
                    aria-label={t('没有帮助')}
                    className="flex flex-1 items-center justify-center gap-1.5 rounded-lg border border-separator py-2 text-sm transition-colors hover:border-accent hover:text-accent"
                  >
                    <ThumbsDown className="size-4" />
                    否
                  </button>
                </div>
              )}
            </div>
          </div>
        </aside>
      </div>

      <footer className="border-t border-separator py-6 text-center text-xs text-muted">
        云枢面板 / CluPanel · 使用文档 · 更新于 {updatedAt}
      </footer>
    </div>
  )
}
