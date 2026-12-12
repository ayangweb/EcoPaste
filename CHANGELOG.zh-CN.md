# 更新日志

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (未发布)

EcoPaste 2.0.0 是使用 Go、NSGo 和 AppKit 开发的原生 macOS 版本，提供原生剪贴板、窗口与设置体验。

### ✨ 新功能

* 启动原生菜单栏应用外壳 ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* 原生采集剪贴板内容 ([d4407c9](https://github.com/ayangweb/EcoPaste/commit/d4407c908737712d4f711cbf22c2c94d0c351fb0))
* 新增原生剪贴板历史列表 ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* 使用 ⌘V 粘贴历史条目 ([8c596b6](https://github.com/ayangweb/EcoPaste/commit/8c596b6b2ff26f32aa66e607dbf5308b515d34f2))
* 识别并脱敏敏感内容 ([5694262](https://github.com/ayangweb/EcoPaste/commit/5694262c938726e33fcc3fe49e36f7745835cb9f))
* 新增保留期清理与清空对话框 ([cdae2fc](https://github.com/ayangweb/EcoPaste/commit/cdae2fc249ca9687cb15fed85013cd92f0d16e67))
* 新增面板内原生内容预览 ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* 新增原生偏好设置窗口 ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* 缓存来源应用图标 ([793609a](https://github.com/ayangweb/EcoPaste/commit/793609aa2a84b1fe6ac5d266b305c198ba4cb229))
* 新增原生备注编辑 ([aaa8554](https://github.com/ayangweb/EcoPaste/commit/aaa8554fb586627dff025e6d632d40712924ed8a))
* 新增原生自定义分组 ([a78b8ad](https://github.com/ayangweb/EcoPaste/commit/a78b8adabfb68e3eb767fed506dd24375aec7e14))
* 焦点切换时固定剪贴板面板 ([2cd2051](https://github.com/ayangweb/EcoPaste/commit/2cd20512ebedb06e5b8a3e5ebc12a2cd96e18a2e))
* 新增原生历史键盘快捷键 ([ac13651](https://github.com/ayangweb/EcoPaste/commit/ac136517d10165d8b70f10a8283e5979f0006c40))
* 新增来源、版本与重启菜单项 ([f3b2222](https://github.com/ayangweb/EcoPaste/commit/f3b2222c5f4347a13320c626f560551460f1cd60))
* 新增存储占用统计与缓存清理 ([75ab20c](https://github.com/ayangweb/EcoPaste/commit/75ab20cf784bfd2dedca47f2814ff917784a16c9))
* 新增登录项开机自启 ([dd9f255](https://github.com/ayangweb/EcoPaste/commit/dd9f2552b4f219cf9354584ddb42b07fb19b2dc8))
* 导出兼容的 ecopastebak 备份 ([5f73469](https://github.com/ayangweb/EcoPaste/commit/5f734694f9f0e21f245db69bb44131e17c49587e))
* 恢复 ecopastebak 备份 ([4a8e978](https://github.com/ayangweb/EcoPaste/commit/4a8e978554fe5b4673c28815f2d32282af5082da))
* 将数据迁移到自定义目录 ([547487b](https://github.com/ayangweb/EcoPaste/commit/547487b239f05a3a400a391e536f7531658ccb76))
* 应用原生外观主题 ([6acf7f2](https://github.com/ayangweb/EcoPaste/commit/6acf7f29b8505673f45f5dbc6f143d80d1b92c60))
* 从面板拖出历史条目 ([25cc5b3](https://github.com/ayangweb/EcoPaste/commit/25cc5b30b53321b32eac3a22466f8b0b740d795c))
* 管理忽略的来源应用 ([54a3381](https://github.com/ayangweb/EcoPaste/commit/54a3381f25b0c8699f2ffe0314315f3c3437192c))
* 在设置中录制全局快捷键 ([d26b4a9](https://github.com/ayangweb/EcoPaste/commit/d26b4a91307fedba9737192ad2ebb3752ea84c59))
* 渲染 HTML 与 RTF 富文本 ([c495977](https://github.com/ayangweb/EcoPaste/commit/c495977b574a5e3e1a82fd082118e42f64c97350))
* 无需重新启动即可切换语言 ([6584ba2](https://github.com/ayangweb/EcoPaste/commit/6584ba2e2268f41bf0794e7411dbe6c5044dc1b8))
* 将原生更新检查交给 Sparkle ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))
* 新增按来源应用分别处理模式 ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* 将导入合并到现有历史 ([6f24af8](https://github.com/ayangweb/EcoPaste/commit/6f24af839fc1d41e733d79a8f6427dee2b3ca3c1))
* 显示文件元数据与图片预览 ([7c79da7](https://github.com/ayangweb/EcoPaste/commit/7c79da7936aa527a171c54193fda1ac75659474c))
* 新增打开、显示与保存操作 ([8a806a4](https://github.com/ayangweb/EcoPaste/commit/8a806a406dd529a09e60b50d0dcb33f3a432b150))
* 强制应用单实例运行 ([0435c88](https://github.com/ayangweb/EcoPaste/commit/0435c88ff48a6af67011c5c9827fa01513a96387))

### 🐛 问题修复

* 启动时保持菜单栏稳定 ([825504a](https://github.com/ayangweb/EcoPaste/commit/825504a14622720dec262d454ae721999a8bd24f))
* 首次打开时停止 AutoFill 窗口闪烁 ([bbc7f99](https://github.com/ayangweb/EcoPaste/commit/bbc7f99c7c7d7206c3c7cf38c9c4f690e4111807))
* 允许将面板拖到菜单栏上方且不重叠 ([b25261f](https://github.com/ayangweb/EcoPaste/commit/b25261f8d4cb316a1ab8812564adc43d91846f32))
* 保证历史列表底部最后一张卡片完整可见 ([ee6ac62](https://github.com/ayangweb/EcoPaste/commit/ee6ac62239d907d9202bb16fab15e0a81be9c02e))
* 保持预览浮层锚定在选中行 ([5d831b9](https://github.com/ayangweb/EcoPaste/commit/5d831b9b205f86faffb01cd8236734263b0502bf))
* 图片无法预览时回退为文件行 ([00e0010](https://github.com/ayangweb/EcoPaste/commit/00e001035fff7039b91e36afc26c70778976a4c7))
* 根据系统语言解析自动语言 ([c8cecf4](https://github.com/ayangweb/EcoPaste/commit/c8cecf481ef40cd33dd96a1134f17adc5b95240f))
* 恢复面板键盘导航与命令快捷键 ([f22537d](https://github.com/ayangweb/EcoPaste/commit/f22537d6010e7605dd0c874de994375bb135f280))
* 始终保持一行选中并保留当前分组 ([053cf6b](https://github.com/ayangweb/EcoPaste/commit/053cf6b6a4b0541507151e4554b09483c01d160c))
* 抑制剪贴板回退采集 ([e2152bf](https://github.com/ayangweb/EcoPaste/commit/e2152bf5150f884d5b5f4beeb58c1d1c4be8c50f))

### ⚡️ 性能优化

* 优化大数据量下的历史列表更新 ([975dc87](https://github.com/ayangweb/EcoPaste/commit/975dc87314231a51b9ccfea5d7281f5da99cfcbc))
* 复用历史行高度测量结果 ([a9d3fab](https://github.com/ayangweb/EcoPaste/commit/a9d3fabf2b06f252701d42a84e9da33166cf5a30))
* 跳过未变化的全文索引更新 ([6f57090](https://github.com/ayangweb/EcoPaste/commit/6f57090bbd56fbc47f4466b890eed93961a7a957))
* 移动数据目录时流式处理文件 ([1047815](https://github.com/ayangweb/EcoPaste/commit/10478151dcea3029e048d42fa8a5b26273c2c37c))
* 激活时刷新权限而非轮询 ([2e5c7ba](https://github.com/ayangweb/EcoPaste/commit/2e5c7ba12cac50be80adcb1d72d04df8aaaf599d))
* 按显示尺寸渲染缓存图标 ([21ebedb](https://github.com/ayangweb/EcoPaste/commit/21ebedb8792cfca17468774b15f04ae2b999e6af))

### ⚠️ 升级说明

* EcoPaste 2.0.0 仅支持 macOS，提供 Apple Silicon（arm64）与 Intel（x86_64）构建。
* 2.0.0 是新的兼容性基线，不会迁移旧版本的设置、数据库、窗口状态或备份；安装前请自行备份需要保留的内容并清理旧版数据。
* 当前构建使用 ad-hoc 签名，未经过 Apple 公证。首次打开如被 macOS 拦截，请前往「系统设置 → 隐私与安全性 → 仍要打开」允许运行。
* 粘贴需要辅助功能权限，预览图片文件需要完全磁盘访问权限；请在系统提示时授权。
