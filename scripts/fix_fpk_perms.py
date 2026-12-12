#!/usr/bin/env python3
"""修正 fpk 包内文件权限位。

背景：Windows 上跑 fnpack 打包时，所有条目都写成 0666（NTFS 没有 unix 权限位，
Go 的 os.Stat 在 Windows 上固定返回 0666）。结果应用中心执行生命周期脚本时直接
`fork/exec .../cmd/install_init: permission denied`，安装报 10237、启动报 10500。

签名链是「RSA 签 checksums.json，checksums 存各文件内容 sha256」，只改 tar 头部
的 mode 字段不动文件内容，checksums 与签名依然有效。所以这里做字节级修补：
只重写每个 header 的 mode 字段并重算 header checksum，其余字节原样保留。

用法：
    python scripts/fix_fpk_perms.py XiaoFeiNiu.fpk          # 就地修补
    python scripts/fix_fpk_perms.py in.fpk -o out.fpk       # 另存
"""
import gzip
import sys

BLOCK = 512
MODE_OFF, MODE_LEN = 100, 8
SIZE_OFF, SIZE_LEN = 124, 12
CKSUM_OFF, CKSUM_LEN = 148, 8
NAME_OFF, NAME_LEN = 0, 100
TYPE_OFF = 156


def parse_octal(raw):
    s = raw.split(b"\0")[0].strip(b" \0")
    if not s:
        return 0
    try:
        return int(s, 8)
    except ValueError:
        return -1


def set_octal(buf, off, length, value):
    # tar 惯例：宽度 (length-1) 位八进制，末字节 NUL
    text = ("%0*o" % (length - 1, value)).encode()
    buf[off:off + length] = text + b"\0"


def header_ok(blk):
    """按 tar 规范校验 checksum，确认这块确实是 header 而不是文件数据。"""
    raw = blk[CKSUM_OFF:CKSUM_OFF + CKSUM_LEN]
    want = parse_octal(raw)
    if want < 0:
        return False
    probe = bytearray(blk)
    probe[CKSUM_OFF:CKSUM_OFF + CKSUM_LEN] = b" " * CKSUM_LEN
    return sum(probe) == want


def wanted_mode(name, is_dir):
    if is_dir:
        return 0o755
    if name.startswith("cmd/"):
        return 0o755
    if name in ("manifest", "LICENSE") or name.startswith("config/"):
        return 0o644
    return 0o644


def fix(data):
    buf = bytearray(data)
    pos = 0
    changed = []
    while pos + BLOCK <= len(buf):
        blk = buf[pos:pos + BLOCK]
        if blk == b"\0" * BLOCK or blk == b"\0" * BLOCK * 1:
            break
        if not header_ok(blk):
            # 不是 header（异常数据块），保守退出
            break
        name = blk[NAME_OFF:NAME_OFF + NAME_LEN].split(b"\0")[0].decode("utf-8", "replace")
        typeflag = blk[TYPE_OFF:TYPE_OFF + 1]
        size = parse_octal(blk[SIZE_OFF:SIZE_OFF + SIZE_LEN])
        if not name:
            break
        is_dir = typeflag in (b"5",)
        want = wanted_mode(name, is_dir)
        cur = parse_octal(blk[MODE_OFF:MODE_OFF + MODE_LEN])
        if cur != want and typeflag not in (b"x", b"g", b"L", b"K"):
            set_octal(buf, pos + MODE_OFF, MODE_LEN, want)
            # 重算 header checksum（此时 cksum 字段仍为原值，先置空格再算）
            probe = bytearray(buf[pos:pos + BLOCK])
            probe[CKSUM_OFF:CKSUM_OFF + CKSUM_LEN] = b" " * CKSUM_LEN
            buf[pos + CKSUM_OFF:pos + CKSUM_OFF + CKSUM_LEN] = ("%06o" % sum(probe)).encode() + b"\0 "
            changed.append((name, cur, want))
        if size < 0:
            break
        pos += BLOCK + ((size + BLOCK - 1) // BLOCK) * BLOCK
    return bytes(buf), changed


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("-")]
    if not args:
        print(__doc__)
        return 2
    src = args[0]
    out = src
    if "-o" in sys.argv:
        out = sys.argv[sys.argv.index("-o") + 1]

    data = open(src, "rb").read()
    packed = data[:2] == b"\x1f\x8b"  # fnpack 产出的 fpk 是 gzip 后的 tar
    if packed:
        data = gzip.decompress(data)
    fixed, changed = fix(data)
    if packed:
        fixed = gzip.compress(fixed, 6, mtime=0)
    if out == src:
        open(src, "wb").write(fixed)
    else:
        open(out, "wb").write(fixed)

    if not changed:
        print("    fpk 权限位已是期望值，无需修补")
    else:
        print("    修正 %d 个条目权限：" % len(changed))
        for name, cur, want in changed:
            print("      %-28s %04o -> %04o" % (name, cur, want))
    return 0


if __name__ == "__main__":
    sys.exit(main())
