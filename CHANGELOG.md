# Changelog

## [2.0.0](https://github.com/ayangweb/EcoPaste/releases/tag/v2.0.0) (Unreleased)

EcoPaste 2.0.0 is a native macOS app built with Go, NSGo and AppKit, with native clipboard, window and settings behavior.

### ✨ Features

* bootstrap native menu bar shell ([d7e3113](https://github.com/ayangweb/EcoPaste/commit/d7e3113d1502419919e6e8bcb567dd59e2c8e3a9))
* capture pasteboard content natively ([d4407c9](https://github.com/ayangweb/EcoPaste/commit/d4407c908737712d4f711cbf22c2c94d0c351fb0))
* add native clipboard history list ([ef10a84](https://github.com/ayangweb/EcoPaste/commit/ef10a844a2cd1d396432dc73e265ad564a9a6bf5))
* paste history items with command-v ([8c596b6](https://github.com/ayangweb/EcoPaste/commit/8c596b6b2ff26f32aa66e607dbf5308b515d34f2))
* detect and redact sensitive content ([5694262](https://github.com/ayangweb/EcoPaste/commit/5694262c938726e33fcc3fe49e36f7745835cb9f))
* add retention cleanup and clear dialog ([cdae2fc](https://github.com/ayangweb/EcoPaste/commit/cdae2fc249ca9687cb15fed85013cd92f0d16e67))
* add native in-panel content preview ([753010c](https://github.com/ayangweb/EcoPaste/commit/753010c1545379c900328c070875c675aac80d4f))
* add native settings window ([ff500ab](https://github.com/ayangweb/EcoPaste/commit/ff500ab9de93593dd7fbb4744760493735adc622))
* cache source application icons ([793609a](https://github.com/ayangweb/EcoPaste/commit/793609aa2a84b1fe6ac5d266b305c198ba4cb229))
* add native note editing ([aaa8554](https://github.com/ayangweb/EcoPaste/commit/aaa8554fb586627dff025e6d632d40712924ed8a))
* add native custom groups ([a78b8ad](https://github.com/ayangweb/EcoPaste/commit/a78b8adabfb68e3eb767fed506dd24375aec7e14))
* pin clipboard panel across focus changes ([2cd2051](https://github.com/ayangweb/EcoPaste/commit/2cd20512ebedb06e5b8a3e5ebc12a2cd96e18a2e))
* add native history keyboard shortcuts ([ac13651](https://github.com/ayangweb/EcoPaste/commit/ac136517d10165d8b70f10a8283e5979f0006c40))
* add source, version and restart items ([f3b2222](https://github.com/ayangweb/EcoPaste/commit/f3b2222c5f4347a13320c626f560551460f1cd60))
* add usage reporting and cache cleanup ([75ab20c](https://github.com/ayangweb/EcoPaste/commit/75ab20cf784bfd2dedca47f2814ff917784a16c9))
* add login item autostart ([dd9f255](https://github.com/ayangweb/EcoPaste/commit/dd9f2552b4f219cf9354584ddb42b07fb19b2dc8))
* export compatible ecopastebak archives ([5f73469](https://github.com/ayangweb/EcoPaste/commit/5f734694f9f0e21f245db69bb44131e17c49587e))
* restore ecopastebak archives ([4a8e978](https://github.com/ayangweb/EcoPaste/commit/4a8e978554fe5b4673c28815f2d32282af5082da))
* move data to a custom directory ([547487b](https://github.com/ayangweb/EcoPaste/commit/547487b239f05a3a400a391e536f7531658ccb76))
* apply native appearance theme ([6acf7f2](https://github.com/ayangweb/EcoPaste/commit/6acf7f29b8505673f45f5dbc6f143d80d1b92c60))
* drag history items out of the panel ([25cc5b3](https://github.com/ayangweb/EcoPaste/commit/25cc5b30b53321b32eac3a22466f8b0b740d795c))
* manage ignored source apps ([54a3381](https://github.com/ayangweb/EcoPaste/commit/54a3381f25b0c8699f2ffe0314315f3c3437192c))
* record global shortcuts in settings ([d26b4a9](https://github.com/ayangweb/EcoPaste/commit/d26b4a91307fedba9737192ad2ebb3752ea84c59))
* render rich HTML and RTF content ([c495977](https://github.com/ayangweb/EcoPaste/commit/c495977b574a5e3e1a82fd082118e42f64c97350))
* switch language without relaunch ([6584ba2](https://github.com/ayangweb/EcoPaste/commit/6584ba2e2268f41bf0794e7411dbe6c5044dc1b8))
* hand native update checks to Sparkle ([f7b96ad](https://github.com/ayangweb/EcoPaste/commit/f7b96ad1db04ce0802d115138d8fc47a738d9bf0))
* add per-app source handling modes ([c51a163](https://github.com/ayangweb/EcoPaste/commit/c51a163372485f0cb1c4f2a64939bea6dc56e5a2))
* merge imports into live history ([6f24af8](https://github.com/ayangweb/EcoPaste/commit/6f24af839fc1d41e733d79a8f6427dee2b3ca3c1))
* show metadata and image previews ([7c79da7](https://github.com/ayangweb/EcoPaste/commit/7c79da7936aa527a171c54193fda1ac75659474c))
* add open reveal and save actions ([8a806a4](https://github.com/ayangweb/EcoPaste/commit/8a806a406dd529a09e60b50d0dcb33f3a432b150))
* enforce a single running instance ([0435c88](https://github.com/ayangweb/EcoPaste/commit/0435c88ff48a6af67011c5c9827fa01513a96387))

### 🐛 Bug Fixes

* keep menu bar stable during launch ([825504a](https://github.com/ayangweb/EcoPaste/commit/825504a14622720dec262d454ae721999a8bd24f))
* stop AutoFill window flashing on first open ([bbc7f99](https://github.com/ayangweb/EcoPaste/commit/bbc7f99c7c7d7206c3c7cf38c9c4f690e4111807))
* allow dragging above menu bar without overlap ([b25261f](https://github.com/ayangweb/EcoPaste/commit/b25261f8d4cb316a1ab8812564adc43d91846f32))
* keep the last history card fully visible at the list bottom ([ee6ac62](https://github.com/ayangweb/EcoPaste/commit/ee6ac62239d907d9202bb16fab15e0a81be9c02e))
* keep popover anchored to the selected row ([5d831b9](https://github.com/ayangweb/EcoPaste/commit/5d831b9b205f86faffb01cd8236734263b0502bf))
* fall back to file row for unreadable image previews ([00e0010](https://github.com/ayangweb/EcoPaste/commit/00e001035fff7039b91e36afc26c70778976a4c7))
* resolve auto language from the system locale ([c8cecf4](https://github.com/ayangweb/EcoPaste/commit/c8cecf481ef40cd33dd96a1134f17adc5b95240f))
* restore panel keyboard navigation and command shortcuts ([f22537d](https://github.com/ayangweb/EcoPaste/commit/f22537d6010e7605dd0c874de994375bb135f280))
* keep a row selected and retain the current group ([053cf6b](https://github.com/ayangweb/EcoPaste/commit/053cf6b6a4b0541507151e4554b09483c01d160c))
* suppress pasteboard fallback captures ([e2152bf](https://github.com/ayangweb/EcoPaste/commit/e2152bf5150f884d5b5f4beeb58c1d1c4be8c50f))

### ⚡️ Performance

* optimize history list updates for large data ([975dc87](https://github.com/ayangweb/EcoPaste/commit/975dc87314231a51b9ccfea5d7281f5da99cfcbc))
* reuse history row measurements ([a9d3fab](https://github.com/ayangweb/EcoPaste/commit/a9d3fabf2b06f252701d42a84e9da33166cf5a30))
* skip unchanged full-text index updates ([6f57090](https://github.com/ayangweb/EcoPaste/commit/6f57090bbd56fbc47f4466b890eed93961a7a957))
* stream files when moving the data directory ([1047815](https://github.com/ayangweb/EcoPaste/commit/10478151dcea3029e048d42fa8a5b26273c2c37c))
* refresh permissions on activation instead of polling ([2e5c7ba](https://github.com/ayangweb/EcoPaste/commit/2e5c7ba12cac50be80adcb1d72d04df8aaaf599d))
* render cached icons at display size ([21ebedb](https://github.com/ayangweb/EcoPaste/commit/21ebedb8792cfca17468774b15f04ae2b999e6af))

### ⚠️ Upgrade Notice

* EcoPaste 2.0.0 is macOS only and ships as Apple Silicon (arm64) and Intel (x86_64) builds.
* 2.0.0 is a new compatibility baseline. It does not migrate settings, databases, window state or backups from earlier versions; clean up old data yourself and back up anything you need before installing.
* The build is ad-hoc signed and not notarized. If macOS blocks the first launch, allow it in System Settings → Privacy & Security → Open Anyway.
* Accessibility permission is required for pasting, and Full Disk Access is required for image file previews. Grant them when macOS prompts.
