#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow", "reportlab"]
# ///
"""Build a messy, realistic test Downloads folder for the omni-folder-tidy demo.

Usage:  ./make_test_downloads.py [--out DIR] [--no-audio] [--small]

Everything in it is invented. Photos are pinned public images from
picsum.photos (cached under ~/.cache/omni-folder-tidy). Voice memos are
rendered with `samantha render`, or macOS `say` when that is missing, and need ffmpeg. The output folder is rebuilt
from scratch each run; expected answers go to manifest.json next to this
script, not into the folder the model sees.
"""
import argparse, json, os, random, shutil, subprocess, sys, urllib.request, zipfile
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont
from reportlab.lib.pagesizes import letter
from reportlab.pdfgen import canvas

HERE = Path(__file__).resolve().parent
CACHE = Path.home() / ".cache" / "omni-folder-tidy"
MANIFEST = []  # {file, kind, about, keywords}


def font(size, bold=False):
    """A plain sans-serif font: fontconfig's pick where there is one, else a system font."""
    candidates = []
    if shutil.which("fc-match"):
        name = "DejaVu Sans:bold" if bold else "DejaVu Sans"
        candidates.append(subprocess.run(["fc-match", "-f", "%{file}", name], capture_output=True, text=True).stdout)
    windows = Path(os.environ.get("WINDIR", r"C:\Windows")) / "Fonts"
    candidates += [windows / ("segoeuib.ttf" if bold else "segoeui.ttf"), windows / ("arialbd.ttf" if bold else "arial.ttf"),
                   "/System/Library/Fonts/Supplemental/Arial Bold.ttf" if bold else "/System/Library/Fonts/Supplemental/Arial.ttf"]
    for path in candidates:
        if path and Path(path).is_file():
            return ImageFont.truetype(str(path), size)
    return ImageFont.load_default(size)


def note(file, kind, about, keywords):
    MANIFEST.append({"file": file, "kind": kind, "about": about, "keywords": keywords})


# ---------- photos ----------
PHOTOS = [
    (1025, "IMG_4382.jpg", "pug dog wrapped in a blanket outdoors", ["pug", "dog", "blanket"]),
    (237, "IMG_4383.jpg", "black puppy looking up", ["puppy", "dog", "black"]),
    (164, "DSC_0193.JPG", "canal with boats and old buildings", ["canal", "boat", "town", "buildings"]),
    (392, "PXL_20261014_183455201.jpg", "Golden Gate Bridge at sunset", ["bridge", "golden gate", "san francisco"]),
    (433, "image (3).jpeg", "brown bear close-up", ["bear"]),
    (488, "20261102_124511.jpg", "salad bowl on a cutting board", ["salad", "food", "bowl"]),
    (1080, "received_738291045.jpeg", "close-up of strawberries", ["strawberries", "strawberry", "fruit"]),
    (180, "photo-1.jpg", "laptop and notebook on a wooden desk", ["laptop", "desk", "notebook"]),
]


def photos(out):
    CACHE.mkdir(parents=True, exist_ok=True)
    for pid, name, about, kw in PHOTOS:
        src = CACHE / f"picsum-{pid}.jpg"
        if not src.exists():
            req = urllib.request.Request(f"https://picsum.photos/id/{pid}/1200/800", headers={"User-Agent": "curl/8"})
            src.write_bytes(urllib.request.urlopen(req, timeout=60).read())
        shutil.copy(src, out / name)
        note(name, "photo", about, kw)


# ---------- screenshots ----------
def window(title, heading, lines, size=(1280, 800), dark=False, dialog=None):
    bg, fg, bar, sub = ("#1e1f22", "#e6e6e6", "#2b2d31", "#9aa0a6") if dark else ("#ffffff", "#202124", "#e8eaed", "#5f6368")
    im = Image.new("RGB", size, bg)
    d = ImageDraw.Draw(im)
    d.rectangle([0, 0, size[0], 44], fill=bar)
    for i, c in enumerate(["#ff5f57", "#febc2e", "#28c840"]):
        d.ellipse([16 + i * 24, 14, 32 + i * 24, 30], fill=c)
    d.text((110, 11), title, font=font(18), fill=fg)
    d.text((60, 84), heading, font=font(34, True), fill=fg)
    y = 150
    for line in lines:
        if line.startswith("# "):
            d.text((60, y), line[2:], font=font(22, True), fill=fg); y += 40
        elif line == "":
            y += 18
        else:
            d.text((60, y), line, font=font(21), fill=sub if line.startswith("  ") else fg); y += 34
    if dialog:
        w, h = 620, 250
        x0, y0 = (size[0] - w) // 2, (size[1] - h) // 2
        d.rounded_rectangle([x0, y0, x0 + w, y0 + h], 14, fill="#f5f5f5", outline="#b0b0b0", width=2)
        d.ellipse([x0 + 30, y0 + 34, x0 + 78, y0 + 82], fill="#d93025")
        d.text((x0 + 47, y0 + 37), "!", font=font(34, True), fill="white")
        d.text((x0 + 100, y0 + 34), dialog[0], font=font(24, True), fill="#202124")
        d.text((x0 + 100, y0 + 80), dialog[1], font=font(18), fill="#444")
        d.rounded_rectangle([x0 + w - 260, y0 + h - 70, x0 + w - 150, y0 + h - 28], 8, fill="#e0e0e0")
        d.text((x0 + w - 238, y0 + h - 62), "Cancel", font=font(18), fill="#202124")
        d.rounded_rectangle([x0 + w - 135, y0 + h - 70, x0 + w - 28, y0 + h - 28], 8, fill="#1a73e8")
        d.text((x0 + w - 118, y0 + h - 62), "Try again", font=font(18), fill="white")
    return im


def screenshots(out):
    shots = [
        ("Screenshot_20261103_142233.png", "printer error dialog", ["printer", "error", "offline"],
         window("Print — Quarterly report.docx", "Print", ["Printer: HP OfficeJet 8020", "Copies: 1", "Pages: All"],
                dialog=("Printer is offline", "HP OfficeJet 8020 could not be reached.\nCheck the cable or Wi-Fi and try again."))),
        ("Screenshot (41).png", "flight booking confirmation", ["flight", "booking", "confirmation", "lisbon"],
         window("Mail — Your trip is confirmed", "Your flight to Lisbon is confirmed",
                ["Booking reference: QK7T2M", "", "# Outbound — Sat 12 Dec 2026", "  Denver (DEN) 17:40  →  Lisbon (LIS) 11:55 +1",
                 "  Flight TP 286 · Seat 23A · 1 checked bag", "", "# Return — Sun 20 Dec 2026", "  Lisbon (LIS) 13:10  →  Denver (DEN) 19:25",
                 "", "Passenger: Maya Okafor", "Total paid: $1,184.20"])),
        ("Screenshot (42).png", "text conversation planning dinner on Friday", ["chat", "dinner", "messages", "friday"],
         window("Messages — Sam", "Sam", ["Sam:  are we still on for dinner friday?", "You:  yes! 7pm at Luca's?",
                "Sam:  perfect. I'll book a table for 4", "You:  can you ask if they have a high chair",
                "Sam:  will do. see you then"], dark=True)),
        ("Screenshot_20261118_091502.png", "online order confirmation for a standing desk", ["order", "desk", "confirmation"],
         window("Northwind Home — Order confirmed", "Thanks, your order is confirmed",
                ["Order #NW-482913 · placed 18 Nov 2026", "", "# Items", "  1 × Standing desk, oak, 60 in        $429.00",
                 "  1 × Cable tray                        $24.00", "", "Shipping: free · arrives 24–26 Nov", "Order total: $453.00"])),
        ("Screen Shot 2026-10-29 at 8.14.07 PM.png", "home wifi network name and password", ["wifi", "wi-fi", "password", "network"],
         window("Router admin — Wireless", "Wireless settings",
                ["Network name (SSID):  Okafor-Home-5G", "Security:  WPA3 Personal", "Password:  maple-river-4471",
                 "", "Guest network:  Okafor-Guest", "Guest password:  welcome2026"])),
        ("Screenshot from 2026-11-21 16-40-12.png", "monthly household budget spreadsheet", ["budget", "spreadsheet", "november"],
         window("Sheets — Household budget", "November budget",
                ["Category            Planned     Actual", "Rent                $1,850      $1,850", "Groceries           $600        $642",
                 "Utilities           $210        $198", "Car                 $320        $320", "Fun                 $200        $265",
                 "", "Total               $3,180      $3,275"])),
    ]
    for name, about, kw, im in shots:
        im.save(out / name)
        note(name, "screenshot", about, kw)


# ---------- PDFs ----------
def pdf(path, title, lines):
    c = canvas.Canvas(str(path), pagesize=letter)
    c.setFont("Helvetica-Bold", 20)
    c.drawString(72, 720, title)
    y = 685
    for line in lines:
        if line.startswith("# "):
            c.setFont("Helvetica-Bold", 12); c.drawString(72, y, line[2:])
        else:
            c.setFont("Helvetica", 11); c.drawString(72, y, line)
        y -= 18
    c.save()


def scan(path, title, lines, seed):
    """Image-only PDF that looks like a phone or flatbed scan."""
    im = Image.new("RGB", (1240, 1600), "#f4f1ea")
    d = ImageDraw.Draw(im)
    d.text((110, 120), title, font=font(46, True), fill="#222")
    y = 230
    for line in lines:
        d.text((110, y), line, font=font(30), fill="#333"); y += 52
    rnd = random.Random(seed)
    im = im.rotate(rnd.uniform(-1.6, 1.6), fillcolor="#d9d5cc", resample=Image.BICUBIC).filter(ImageFilter.GaussianBlur(0.7))
    im.save(path, "PDF", resolution=150)


def pdfs(out):
    docs = [
        ("invoice.pdf", "plumber invoice for a kitchen sink repair", ["invoice", "plumbing", "plumber"],
         "Brightwater Plumbing — Invoice 2291",
         ["Bill to: Maya Okafor, 418 Alder St, Denver CO", "Date: 6 Nov 2026", "", "# Work done", "Replace kitchen sink trap and supply line",
          "Labor 1.5 h ................ $180.00", "Parts ...................... $46.50", "", "# Total due: $226.50", "Due by 20 Nov 2026"]),
        ("document.pdf", "electricity bill for October", ["electric", "bill", "utility", "october"],
         "Front Range Power — Monthly statement",
         ["Account 5581-203-77 · Maya Okafor", "Service period: 1 Oct – 31 Oct 2026", "", "Electricity used: 612 kWh",
          "Energy charge .............. $79.56", "Delivery charge ............ $31.20", "Taxes and fees ............. $8.14", "",
          "# Amount due: $118.90 by 22 Nov 2026"]),
        ("Document (2).pdf", "apartment lease renewal letter", ["lease", "renewal", "apartment", "rent"],
         "Alder Street Apartments — Lease renewal offer",
         ["Dear Maya Okafor,", "", "Your lease for unit 3B ends on 31 January 2027.", "We are pleased to offer a 12-month renewal at $1,895 per month.",
          "Please sign and return this letter by 15 December 2026.", "", "Sincerely,", "Priya Raman, Property Manager"]),
        ("boardingpass.pdf", "boarding pass Denver to Lisbon", ["boarding pass", "flight", "lisbon"],
         "Boarding pass",
         ["Passenger: OKAFOR / MAYA", "Flight TP 286 · Sat 12 Dec 2026", "From: Denver (DEN)   To: Lisbon (LIS)",
          "Boarding 16:55 · Gate B32 · Seat 23A · Group 3", "Booking reference QK7T2M"]),
        ("final_FINAL_v3.pdf", "resume for Maya Okafor, product designer", ["resume", "cv", "designer"],
         "Maya Okafor — Product Designer",
         ["maya@example.com · Denver, CO", "", "# Experience", "Senior Product Designer, Lumen Health — 2023 to present",
          "Product Designer, Trailhead Maps — 2019 to 2023", "", "# Education", "BFA Graphic Design, University of Colorado, 2018",
          "", "# Skills", "Design systems, prototyping, user research"]),
        ("statement_1126.pdf", "bank account statement for October", ["bank", "statement", "checking"],
         "Summit Credit Union — Checking statement",
         ["Account ending 4410 · 1 Oct – 31 Oct 2026", "", "Opening balance ............. $4,212.08", "Deposits ................... $5,640.00",
          "Withdrawals ................ $4,988.41", "# Closing balance: $4,863.67"]),
        ("ESP-4500_UM_EN.pdf", "espresso machine user manual", ["manual", "espresso", "coffee"],
         "Caffia ESP-4500 Espresso Machine — User manual",
         ["# Before first use", "Rinse the water tank and fill to the MAX line.", "Run two cycles of clear water through the group head.", "",
          "# Daily cleaning", "Empty the drip tray and wipe the steam wand after every use.", "", "# Descaling", "Descale every two months with a citric acid solution."]),
    ]
    for name, about, kw, title, lines in docs:
        pdf(out / name, title, lines)
        note(name, "pdf", about, kw)
    shutil.copy(out / "invoice.pdf", out / "invoice (1).pdf")
    note("invoice (1).pdf", "pdf", "exact duplicate of invoice.pdf", ["invoice", "plumbing", "duplicate"])
    scans = [
        ("scan0003.pdf", "dentist receipt (scanned)", ["dentist", "dental", "receipt"], "Cherry Creek Dental — Receipt",
         ["Patient: Maya Okafor", "Date: 28 Oct 2026", "", "Cleaning and exam ........ $145.00", "Bitewing x-rays .......... $60.00",
          "Insurance paid ........... -$164.00", "", "Paid by card: $41.00", "Thank you!"]),
        ("scan0004.pdf", "school field trip permission slip (scanned)", ["permission", "field trip", "school"], "Lincoln Elementary — Field trip permission",
         ["Student: Theo Okafor   Grade 3", "Trip: Denver Museum of Nature & Science", "Date: Thursday 10 December 2026", "Cost: $12, due 4 December",
          "", "I give permission for my child to attend.", "", "Parent signature: ______________________"]),
    ]
    for i, (name, about, kw, title, lines) in enumerate(scans):
        scan(out / name, title, lines, i)
        note(name, "pdf-scan", about, kw)


# ---------- voice memos ----------
MEMOS = [
    ("New Recording 7.m4a", "reminder to call the dentist and move an appointment", ["dentist", "appointment", "reminder"],
     "Reminder for tomorrow. Call the dentist and move the cleaning appointment to Friday afternoon."),
    ("New Recording 8.m4a", "grocery list", ["grocery", "groceries", "shopping", "list"],
     "Grocery list. Eggs, oat milk, two onions, garlic, spinach, a lemon, pasta, and coffee beans. Also dish soap."),
    ("AUD-20261101-WA0003.ogg", "voice message about picking Theo up from soccer practice", ["soccer", "pick up", "theo", "practice"],
     "Hey, it's me. Can you pick Theo up from soccer practice today at five thirty? I am stuck in a meeting until six. Thanks."),
    ("voice_001.wav", "notes from a kitchen remodel call with a contractor", ["kitchen", "remodel", "contractor", "quote"],
     "Notes from the call with the contractor. Kitchen remodel quote is eighteen thousand dollars. Cabinets take six weeks. "
     "They can start in February. I need to pick a countertop by next Friday."),
]


def memos(out):
    for name, about, kw, text in MEMOS:
        dst = out / name
        wav = CACHE / (Path(name).stem.replace(" ", "_") + ".wav")
        if not wav.exists():
            txt = CACHE / "memo.txt"
            txt.write_text(text + "\n")
            if shutil.which("samantha"):
                subprocess.run(["samantha", "render", str(txt), "--out", str(wav), "--json"], check=True, capture_output=True, cwd="/tmp")
            elif shutil.which("say"):  # macOS built-in voice
                aiff = CACHE / "memo.aiff"
                subprocess.run(["say", "-o", str(aiff), "-f", str(txt)], check=True)
                subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(aiff), "-ar", "24000", "-ac", "1", str(wav)], check=True)
            elif shutil.which("powershell"):  # Windows built-in voice
                subprocess.run(["powershell", "-NoProfile", "-NonInteractive", "-Command",
                                "Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; "
                                "$s.SetOutputToWaveFile($env:JUNO_WAV); $s.Speak((Get-Content -Raw $env:JUNO_TXT)); $s.Dispose()"],
                               check=True, env={**os.environ, "JUNO_WAV": str(wav), "JUNO_TXT": str(txt)})
            else:
                sys.exit("voice memos need `samantha`, macOS `say` or Windows PowerShell; pass --no-audio to skip them")
        if dst.suffix == ".wav":
            shutil.copy(wav, dst)
        else:
            codec = ["-c:a", "aac"] if dst.suffix == ".m4a" else ["-c:a", "libopus"]
            subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(wav), *codec, str(dst)], check=True)
        note(name, "audio", about, kw)


# ---------- everything else ----------
def other(out):
    rnd = random.Random(7)
    for name in ["zoom_amd64.deb", "Slack-4.41.105-x86_64.AppImage", "balenaEtcher-2.1.0.dmg"]:
        (out / name).write_bytes(rnd.randbytes(4096))
        note(name, "installer", "application installer", ["installer", "app"])
    (out / "Unconfirmed 558214.crdownload").write_bytes(rnd.randbytes(2048))
    note("Unconfirmed 558214.crdownload", "partial", "unfinished browser download", ["incomplete", "partial"])
    with zipfile.ZipFile(out / "archive(2).zip", "w") as z:
        z.writestr("wedding-playlist/track-list.txt", "1. At Last\n2. September\n3. Lovely Day\n")
        z.writestr("wedding-playlist/notes.txt", "First dance is track 1.\n")
    note("archive(2).zip", "archive", "zip of a wedding playlist", ["wedding", "playlist", "archive"])
    (out / "export.csv").write_text(
        "date,description,amount\n2026-10-02,KING SOOPERS #41,-86.12\n2026-10-03,PAYROLL LUMEN HEALTH,2820.00\n"
        "2026-10-05,FRONT RANGE POWER,-118.90\n2026-10-09,SHELL OIL 5521,-47.30\n")
    note("export.csv", "data", "bank transaction export for October", ["bank", "transactions", "export"])
    (out / "untitled.txt").write_text("gift ideas\n- mom: gardening gloves, that mystery novel\n- theo: lego space set\n- sam: coffee subscription\n")
    note("untitled.txt", "text", "gift ideas list", ["gift", "ideas"])


# Folders the harness offers, and which ones count as right for each file.
# "harness" means the harness files it by rule without asking the model.
FOLDERS = ["Photos", "Money", "Travel", "Home", "Work", "Family", "Notes", "Other"]
EXPECTED = {
    "IMG_4382.jpg": ["Photos"], "IMG_4383.jpg": ["Photos"], "DSC_0193.JPG": ["Photos", "Travel"],
    "PXL_20261014_183455201.jpg": ["Photos", "Travel"], "image (3).jpeg": ["Photos"], "20261102_124511.jpg": ["Photos"],
    "received_738291045.jpeg": ["Photos"], "photo-1.jpg": ["Photos", "Work"],
    "Screenshot_20261103_142233.png": ["Work", "Other"], "Screenshot (41).png": ["Travel"],
    "Screenshot (42).png": ["Family", "Notes", "Other"], "Screenshot_20261118_091502.png": ["Money", "Home"],
    "Screen Shot 2026-10-29 at 8.14.07 PM.png": ["Home"], "Screenshot from 2026-11-21 16-40-12.png": ["Money"],
    "invoice.pdf": ["Money", "Home"], "invoice (1).pdf": ["harness"], "document.pdf": ["Money", "Home"],
    "Document (2).pdf": ["Home"], "boardingpass.pdf": ["Travel"], "final_FINAL_v3.pdf": ["Work"],
    "statement_1126.pdf": ["Money"], "ESP-4500_UM_EN.pdf": ["Home"], "scan0003.pdf": ["Money"], "scan0004.pdf": ["Family"],
    "New Recording 7.m4a": ["Notes"], "New Recording 8.m4a": ["Notes", "Home"], "AUD-20261101-WA0003.ogg": ["Family", "Notes"],
    "voice_001.wav": ["Home", "Notes"], "export.csv": ["Money"], "untitled.txt": ["Notes", "Family"],
    "archive(2).zip": ["harness"], "zoom_amd64.deb": ["harness"], "Slack-4.41.105-x86_64.AppImage": ["harness"],
    "balenaEtcher-2.1.0.dmg": ["harness"], "Unconfirmed 558214.crdownload": ["harness"],
}


# The short demo: one of everything that matters, including the duplicate
# pair, a scan, two recordings and the unfinished download.
SMALL = {
    "IMG_4382.jpg", "DSC_0193.JPG", "PXL_20261014_183455201.jpg", "Screenshot (41).png", "Screenshot_20261103_142233.png",
    "scan0003.pdf", "invoice.pdf", "invoice (1).pdf", "final_FINAL_v3.pdf", "document.pdf",
    "New Recording 7.m4a", "AUD-20261101-WA0003.ogg", "zoom_amd64.deb", "Unconfirmed 558214.crdownload",
}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", type=Path, default=HERE.parent / "test-downloads")
    ap.add_argument("--no-audio", action="store_true")
    ap.add_argument("--small", action="store_true", help="only 14 of the files, for a short demo")
    ap.add_argument("--if-missing", action="store_true", help="do nothing if the folder is already there")
    a = ap.parse_args()
    out = a.out.resolve()
    if a.if_missing and out.exists():
        return
    if out.exists():
        if not (out / ".omni-test-folder").exists():
            sys.exit(f"refusing to replace {out}: not a folder this script made")
        shutil.rmtree(out)
    out.mkdir(parents=True)
    photos(out); screenshots(out); pdfs(out); other(out)
    if not a.no_audio:
        memos(out)
    if a.small:
        for p in out.iterdir():
            if p.name not in SMALL:
                p.unlink()
    # spread modification times over the last ~8 weeks so the folder looks lived in
    rnd, base = random.Random(11), 1795564800  # 2026-11-25
    for p in sorted(out.iterdir()):
        t = base - rnd.randint(0, 56 * 86400)
        os.utime(p, (t, t))
    (out / ".omni-test-folder").write_text("made by make_test_downloads.py; safe to delete\n")
    if a.small or a.no_audio:  # the manifest describes the full folder; leave it alone
        print(f"{len(list(out.iterdir())) - 1} files in {out}")
        return
    for m in MANIFEST:
        m["folders"] = EXPECTED[m["file"]]
    (HERE / "manifest.json").write_text(json.dumps({"folders": FOLDERS, "files": MANIFEST}, indent=2) + "\n")
    print(f"{len(MANIFEST)} files in {out}")


if __name__ == "__main__":
    main()
