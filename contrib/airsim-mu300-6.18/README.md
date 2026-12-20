# U30 Air 6.18.67 DSP 预留与音频候选

感谢 [LittleNineTails 的 PR #8](https://github.com/kai-wu-cortex/airsim-mu300/pull/8)。本目录保留作者的构建方案并将其适配为单独的实验配置。作者报告的设备结果只适用于作者的组合。本分支尚未在 U30 Air 验证启动、USB、回退和双向通话。

## 固定输入

- 原厂基线为 [mu300-linux v2026.12.08.1 的 6.18 包](https://github.com/dikeckaan/mu300-linux/releases/download/v2026.12.08.1/mu300-kernel-6.18.tar.gz)，源码提交为 `e1e2b7f55edd546b692add0ac88a5f95ee050e0c`。请在本地保留原包，命名为 `kernel.tgz`。
- 仅预留 DSP 的裸 Image 来自 [作者修改电源策略前的版本](https://github.com/LittleNineTails/airsim-mu300-6.18/tree/fb7864d1f0c46f46ebfba3ae575bfeead6e74e60)，Actions 产物 16263921315。只在匹配的平台预留从 0xaf700000 开始的 9 MiB。沿用原厂 LK 前缀、ramdisk 和模块，未采用 3A 充电或 PD 修改。没有引入改电源策略的脚本。
- `ci/dsp-kernel.yml` 是供审阅的内核源码补丁及构建步骤，不会在本仓库触发。构建时间等变化会改变摘要。为避免依赖短期 CI 产物，`dsp-image.xor.gz` 保存了原厂裸 Image 与上述固定 Image 按字节异或后的压缩差异。审计工具对原包、差异和还原结果分别校验。它不接受其他构建。
- `third_party/audio-6.18.67.tar.gz` 保存[作者的模块包](https://github.com/LittleNineTails/airsim-mu300-6.18/releases/download/v0.1.3-6.18.67/6.18.67-audio-modules.tar.gz)，25 个模块与电源改动前的产物 16264787291 逐文件一致。对应 [mu300-audio 源码](https://github.com/heyzg/mu300-audio/tree/f90c9767b2c6a565a54cff48a34e3267e1e091d9) 保存在 `third_party/mu300-audio-f90c976.tar.gz`，含 LICENSE 和 kernel/COPYING。模块构建参考 `bash build.sh`，需要联网的 ARM64 Linux 和 Docker。构建产物不会替换安装包中的固定副本。

## 离线复核

在仓库根目录执行，需要 Python 3 和可读取 AArch64 ELF 的 GNU nm。输入目录只需原厂 kernel.tgz。如存在裸 Image，工具会直接校验它。输出文件必须不存在。

```sh
python3 contrib/airsim-mu300-6.18/verify.py out/pr8 \
  --output out/pr8/mu300-kernel-6.18.67-dsp.tar.gz
shasum -a 256 out/pr8/mu300-kernel-6.18.67-dsp.tar.gz
```

省略 --output 只做校验。工具核对 IKCONFIG、模块架构、vermagic、原厂依赖及固定镜像的导出表。25 个模块共 1,065 处强符号引用，涉及 500 个不同符号。该构建未启用 CONFIG_MODVERSIONS，不能据此验证类型布局、所有运行时 ABI 或音质。详见 [审计数据](audit.json)。压缩器版本可影响 gzip 摘要，受保护入口还要求解压后整份 tar 的摘要与审计数据一致。

## 设备边界

[LuCI 使用与验收](../../docs/KERNEL_SELECTION.md) 和[部署手册](../../docs/DEPLOYMENT.md)说明了检查与切换的区别。APK 只提供音频工具和模块，不带可写入的启动镜像。安装、打开页面和选择版本均不会切换内核。没有复用 PR 中直接修改设备安装器和跳过既有保护的试验流程。
