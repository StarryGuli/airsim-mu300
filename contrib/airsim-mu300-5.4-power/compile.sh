#!/bin/bash
# SPDX-License-Identifier: GPL-2.0-only
set -euo pipefail
recipe=$(cd "$(dirname "$0")" && pwd)
for path in "$@"; do
    [[ $path = /* ]] || { echo 'Pass absolute paths' >&2; exit 1; }
done
cd "${1:?prepared kernel source}"
base=${2:?prepared OpenWrt .config}
fragment=${3:?u30air.fragment}
out=${4:?output directory}
test -f .airsim-prepared
expected=1057cb97e0d2d7f26816e8bf7841faac1153833a01d4893cdc196b75ae6356b3
config_sum() { grep -E '^(CONFIG_|# CONFIG_)' "$1" | LC_ALL=C sort | sha256sum | cut -d' ' -f1; }
[[ $(config_sum "$base") == "$expected" ]] || { echo "Incorrect base .config" >&2; exit 1; }
mkdir -p "$out"
work=$(mktemp -d)
k=$work/kernel
m=$work/drivers/vendor/common/sqc_v8
mkdir -p "$k" "$m"
sha256sum -c <<SUM
fe128213f23ecbe29a670a4207778b27b6820fd2ce9c90012f4e6a5809cb3ecc  include/linux/usb/sprd_tcpm.h
a21be88b8ea9bf5be27019086ceb2468bfaef740e708aa6110d7f3a2929d6de0  include/linux/usb/sprd_pd.h
45cbd49c9e5b7b408103d73c836eab9343576cb4404ebdf67bf6ccc3f80ee46e  drivers/usb/typec/tcpm/sprd_tcpm.c
e90e3ab8e6758ac64fd3d339c0cdc3d386ab7bd420420f62a9408d46903fa2f6  drivers/vendor/common/sqc_v8/Makefile
dbb8cc1b6520e7d6bbc5f147a788d0b57ac421031c7128c39bf810398aed8656  drivers/vendor/common/sqc_v8/sqc_bq2560x.c
d8cced64269f06cd825df966762ed5c710f7a64d5f4e72421c83ac234c2b5aa9  drivers/vendor/common/sqc_v8/sqc_bq2560x.h
aff297247bf470d55c53d2a59df4d9f35489b15f8e2f300681262c0610f4bfd4  $fragment
SUM
cp drivers/vendor/common/sqc_v8/sqc_bq2560x.{c,h} "$m/"
cp "$recipe/u30air_power.h" "$m/"
patch -d "$work" --fuzz=0 -p1 < "$recipe/sqc-5.4.patch"
echo 'obj-m += sqc_bq2560x.o' > "$m/Makefile"
grep -vE '^(obj-|sqc_charger-)' drivers/vendor/common/sqc_v8/Makefile >> "$m/Makefile"
cc -Wall -Werror -std=c11 -I"$m" "$recipe/test.c" -o "$work/test"
"$work/test"
cp "$base" "$k/.config"
(cd "$work"; KCONFIG_CONFIG="$k/.config" "$OLDPWD/scripts/kconfig/merge_config.sh" -m -O "$k" "$k/.config" "$fragment")
build=(make -s O="$k" ARCH=arm64 LLVM=1 LLVM_IAS=1 CC=clang LD=ld.lld -j3)
"${build[@]}" olddefconfig
"${build[@]}" modules_prepare
grep -Fx '#define UTS_RELEASE "5.4.254-gb50db5b6224c"' "$k/include/generated/utsrelease.h"
while read -r option; do
    [[ $option != CONFIG_* ]] || grep -Fxq "$option" "$k/.config" || exit 1
done < "$fragment"
"${build[@]}" M="$m" sqc_bq2560x.o
echo "U30 module config $(config_sum "$k/.config")"
# Collect the actual exports of the U30-specific dependencies. None of
# these intermediate modules are copied or installed.
sym=${5:?original OpenWrt 5.4 Module.symvers}
echo "4b5721bca1e8264790baf7500d706f97d7891683d03c50be98823689556ece7d  $sym" | sha256sum -c -
"${build[@]}" drivers/vendor/common/power/zte_misc.ko \
    drivers/vendor/common/sqc_v8/{sqc_charger,sqc_netlink}.ko \
    drivers/power/supply/sprd_battery_info.ko drivers/power/zte_supply/zte_power_supply.ko
mv "$k/Module.symvers" "$work/u30.symvers"
awk 'NR==FNR {crc[$2]=$1;print;next}
    $2 in crc {if (crc[$2]!=$1) { print "CRC mismatch: "$2 > "/dev/stderr"; exit 1 }; next}
    {print}' "$sym" "$work/u30.symvers" > "$k/Module.symvers"
"${build[@]}" M="$m" modules
llvm-strip --strip-debug -o "$out/sqc_bq2560x.ko" "$m/sqc_bq2560x.ko"
llvm-nm -u "$out/sqc_bq2560x.ko" > "$out/imports.txt"
