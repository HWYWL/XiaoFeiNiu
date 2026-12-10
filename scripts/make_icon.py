"""生成小肥牛面板图标：品牌蓝底 + 白色牛头"""
from PIL import Image, ImageDraw

S = 512
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(img)

BRAND = (22, 93, 255, 255)
WHITE = (255, 255, 255, 255)
DARK = (16, 42, 110, 255)

# 圆角底
d.rounded_rectangle([0, 0, S, S], radius=int(S * 0.24), fill=BRAND)

cx = S / 2
# 牛角（左右各一条上翘的弧）
horn_w = int(S * 0.055)
d.arc([cx - 210, 70, cx - 40, 250], start=200, end=310, fill=WHITE, width=horn_w)
d.arc([cx + 40, 70, cx + 210, 250], start=230, end=340, fill=WHITE, width=horn_w)

# 耳朵
d.ellipse([cx - 210, 150, cx - 110, 235], fill=WHITE)
d.ellipse([cx + 110, 150, cx + 210, 235], fill=WHITE)

# 头（上宽下窄的圆角）
d.rounded_rectangle([cx - 130, 120, cx + 130, 330], radius=110, fill=WHITE)
d.rounded_rectangle([cx - 92, 250, cx + 92, 400], radius=72, fill=WHITE)

# 眼睛
d.ellipse([cx - 88, 205, cx - 44, 249], fill=DARK)
d.ellipse([cx + 44, 205, cx + 88, 249], fill=DARK)

# 鼻子（口鼻部）
d.rounded_rectangle([cx - 78, 300, cx + 78, 392], radius=46, fill=(232, 240, 255, 255))
d.ellipse([cx - 46, 330, cx - 18, 362], fill=DARK)
d.ellipse([cx + 18, 330, cx + 46, 362], fill=DARK)
d.arc([cx - 16, 352, cx + 16, 380], start=20, end=160, fill=DARK, width=8)

# 角尖高光小点，避免整体太平
d.ellipse([cx - 22, 148, cx + 22, 176], fill=(255, 255, 255, 90))

img.save("ICON_512.png")
for size, path in [(256, "ICON_256.PNG"), (64, "ICON.PNG"), (128, "ui/images/icon_128.png"),
                   (64, "ui/images/icon_64.png"), (256, "ui/images/icon_256.png"),
                   (128, "app/web/assets/logo.png")]:
    img.resize((size, size), Image.LANCZOS).save(path)
print("icons written")
