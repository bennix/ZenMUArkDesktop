# ZenMUArkDesktop

中文 | [English](#english)

ZenMUArkDesktop 是基于 Arkloop 的桌面端定制版本，重点加入了 ZenMux 模型入口、图片生成、视频生成、参考图输入、会话产物导出、工作目录与 Skill 等桌面使用能力。

本仓库基于上游开源项目：

- 上游仓库 / Upstream: [qqqqqf-q/Arkloop](https://github.com/qqqqqf-q/Arkloop)
- 本仓库 / This fork: [bennix/ZenMUArkDesktop](https://github.com/bennix/ZenMUArkDesktop)

## 说明

本仓库是一个干净发布副本，不包含本地 `.env`、构建产物、桌面 release 目录、真实 API Key 或本地配置文件。ZenMux / OpenAI / Anthropic / Gemini 等服务的 API Key 需要用户在应用设置中自行配置。

## 主要改动

- ZenMux 供应商配置入口
- ZenMux 模型列表加载与筛选
- 图片生成与视频生成工具链
- 最多 5 张参考图上传与缩略图展示
- 生成图片的保存、复制、平移、缩放
- 生成视频播放
- Markdown 与 LaTeX 渲染
- Skill 导入与对话框 `~` 调用
- 当前工作目录选择、文件上下文 `@` 调用
- 会话批量删除
- 会话批量导出，包含消息、图片、视频、源码、附件等产物

## 开发

```bash
pnpm install

cd src/apps/web
pnpm type-check
pnpm build

cd ../desktop
pnpm type-check
pnpm build:web
pnpm build:electron
pnpm exec electron-builder --mac --arm64 --dir
```

## 安全

不要把真实 API Key、`.env`、桌面本地配置、数据库、release 包或日志提交到仓库。仓库已包含 `.gitignore` 规则，但提交前仍建议运行：

```bash
rg -n --hidden --glob '!**/.git/**' 'sk-[A-Za-z0-9_-]{20,}|sk-ss-v1-[A-Za-z0-9]+|api[_-]?key'
```

## 许可证

本项目继承上游 Arkloop 的许可证与限制。详见 [LICENSE](LICENSE)。

---

# English

[中文](#zenmuarkdesktop) | English

ZenMUArkDesktop is a desktop-focused customization based on Arkloop. It adds ZenMux model integration, image generation, video generation, reference image input, conversation artifact export, workspace directory support, and Skill workflows.

This repository is based on the upstream open-source project:

- Upstream: [qqqqqf-q/Arkloop](https://github.com/qqqqqf-q/Arkloop)
- This fork: [bennix/ZenMUArkDesktop](https://github.com/bennix/ZenMUArkDesktop)

## Notes

This repository is a clean publishing copy. It does not include local `.env` files, build artifacts, desktop release outputs, real API keys, or local configuration files. API keys for ZenMux, OpenAI, Anthropic, Gemini, and other providers must be configured by the user in the app settings.

## Highlights

- ZenMux provider configuration
- ZenMux model loading and filtering
- Image and video generation toolchains
- Up to 5 reference image uploads with thumbnails
- Generated image save, copy, pan, and zoom
- Generated video playback
- Markdown and LaTeX rendering
- Skill import and `~` invocation in chat
- Workspace directory selection and `@` file context insertion
- Bulk conversation deletion
- Bulk conversation export with messages, images, videos, source code, attachments, and other artifacts

## Development

```bash
pnpm install

cd src/apps/web
pnpm type-check
pnpm build

cd ../desktop
pnpm type-check
pnpm build:web
pnpm build:electron
pnpm exec electron-builder --mac --arm64 --dir
```

## Security

Do not commit real API keys, `.env` files, local desktop configuration, databases, release packages, or logs. The repository includes `.gitignore` rules, but it is still recommended to scan before committing:

```bash
rg -n --hidden --glob '!**/.git/**' 'sk-[A-Za-z0-9_-]{20,}|sk-ss-v1-[A-Za-z0-9]+|api[_-]?key'
```

## License

This project inherits the upstream Arkloop license and restrictions. See [LICENSE](LICENSE).

## Official distribution territory and assumption of risk

**Worldwide distribution excluding the European Economic Area (EEA).** The maintainer offers this non-commercial community release outside the EEA. The maintainer distributes this release free of charge, does not display advertisements in it, and does not collect or monetize users’ personal data in connection with its distribution. The EEA comprises the Member States of the European Union, Iceland, Liechtenstein and Norway. The maintainer does not offer official installers, system images, pre-built binaries, binary updates or support to persons located in the EEA. If you are located in the EEA, please do not download these materials from the maintainer’s official distribution channels.

**Source code and future releases.** The license accompanying each version governs that version. For any future version expressly released under separate terms excluding the EEA, persons located in the EEA must not download, clone or compile the covered source code to the extent provided by those terms and permitted by applicable law. This notice preserves rights already granted, including rights under applicable open-source and third-party licenses.

**Disclaimer and user responsibility.** To the fullest extent permitted by applicable law, the software and associated materials are provided “as is,” without warranty of any kind. Users assume the risks of their own acquisition, compilation, installation and use, and are responsible for complying with laws applicable to their conduct. Back up important data, isolate experimental workflows and verify automated output. To the fullest extent permitted by law, the maintainer disclaims liability for loss of data, damage to systems or other loss arising from such use. Mandatory statutory rights and liability that cannot lawfully be excluded remain unaffected.
