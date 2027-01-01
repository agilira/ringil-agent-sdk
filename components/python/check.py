"""Tries the libraries of Ringil's Python on the system it is for, offline.

    python -I -B check.py

Each does the work it is there for: a file made, and read back by another.
Copyright (c) 2026 AGILira - A. Giordano, SPDX: MPL-2.0
"""
import io
import os
import sys
import tempfile
import time


def pdf(at):
    from reportlab.pdfgen import canvas
    import pdfplumber
    import pypdf
    import pypdfium2

    c = canvas.Canvas(at + ".pdf")
    c.drawString(72, 720, "Perché no: 1.234,50 €")
    c.showPage()
    c.save()
    with pdfplumber.open(at + ".pdf") as d:
        assert "Perché no: 1.234,50 €" in d.pages[0].extract_text()
    w = pypdf.PdfWriter(clone_from=at + ".pdf")
    w.encrypt("segreta", algorithm="AES-256")
    w.write(at + "-chiuso.pdf")
    assert len(pypdf.PdfReader(at + "-chiuso.pdf", password="segreta").pages) == 1
    d = pypdfium2.PdfDocument(at + ".pdf")
    assert d[0].render().to_pil().width > 500
    d.close()


def office(at):
    import docx
    import openpyxl
    import pandas
    import pptx

    d = docx.Document()
    d.add_heading("Città", 1)
    d.save(at + ".docx")
    assert docx.Document(at + ".docx").paragraphs[0].text == "Città"
    pandas.DataFrame({"voce": ["pane", "olio"], "euro": [1.5, 9.0]}).to_excel(at + ".xlsx", index=False, engine="xlsxwriter")
    assert pandas.read_excel(at + ".xlsx")["euro"].sum() == 10.5
    b = openpyxl.load_workbook(at + ".xlsx")
    assert b.active["A2"].value == "pane"
    b.close()
    p = pptx.Presentation()
    p.slides.add_slide(p.slide_layouts[0]).shapes.title.text = "Ciao"
    p.save(at + ".pptx")
    assert pptx.Presentation(at + ".pptx").slides[0].shapes.title.text == "Ciao"


def pictures(at):
    import matplotlib

    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    import seaborn
    from PIL import Image, ImageDraw, ImageFont

    seaborn.barplot(x=["a", "b"], y=[1, 2])
    plt.title("Vendite")
    plt.savefig(at + ".png")
    for kind in "webp", "avif", "jpeg":
        Image.open(at + ".png").convert("RGB").save(at + "." + kind)
        assert Image.open(at + "." + kind).size == (640, 480)
    ImageDraw.Draw(Image.new("RGB", (90, 30))).text((2, 2), "È", font=ImageFont.load_default(20))


def pages(_):
    import bs4
    import jinja2
    import lxml.html
    import markdown
    import requests

    html = jinja2.Template("<main>{{ t }}</main>").render(t=markdown.markdown("**sì**"))
    assert bs4.BeautifulSoup(html, "lxml").strong.text == lxml.html.fromstring(html).findtext(".//strong") == "sì"
    assert os.path.exists(requests.certs.where())


def main():
    if isinstance(sys.stdout, io.TextIOWrapper):
        sys.stdout.reconfigure(encoding="utf-8")
    failed = 0
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as d:
        os.environ["MPLCONFIGDIR"] = d
        for one in pdf, office, pictures, pages:
            t = time.monotonic()
            try:
                one(os.path.join(d, one.__name__))
                print(f"ok   {one.__name__} {time.monotonic() - t:.1f}s")
            except Exception as e:
                failed += 1
                print(f"FAIL {one.__name__}: {type(e).__name__}: {e}")
    sys.exit(failed > 0)


main()
