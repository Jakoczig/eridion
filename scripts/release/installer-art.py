"""Renders the Windows installer's pictures from their SVG sources.

Usage: python3 scripts/release/installer-art.py   (needs PyGObject; the
results are committed, so building an installer does not run this)
"""
import os
import pathlib
import tempfile

root = pathlib.Path(__file__).resolve().parents[2]
conf = tempfile.NamedTemporaryFile('w', suffix='.conf', delete=False)
conf.write(f"<?xml version='1.0'?><!DOCTYPE fontconfig SYSTEM 'fonts.dtd'><fontconfig><dir>{root}/src/client/public/fonts</dir><cachedir>{tempfile.mkdtemp()}</cachedir></fontconfig>")
conf.close()
os.environ['FONTCONFIG_FILE'] = conf.name

import gi  # noqa: E402
gi.require_version('GdkPixbuf', '2.0')
from gi.repository import GdkPixbuf  # noqa: E402

folder = root / 'resources/installer/windows'
for name in ('panel', 'header'):
    picture = GdkPixbuf.Pixbuf.new_from_file(str(folder / f'{name}.svg'))
    flat = GdkPixbuf.Pixbuf.new(GdkPixbuf.Colorspace.RGB, False, 8, picture.get_width(), picture.get_height())
    flat.fill(0x05090CFF)
    picture.composite(flat, 0, 0, picture.get_width(), picture.get_height(), 0, 0, 1, 1, GdkPixbuf.InterpType.BILINEAR, 255)
    flat.savev(str(folder / f'{name}.bmp'), 'bmp', [], [])
    flat.savev(str(pathlib.Path(tempfile.gettempdir()) / f'eridion-{name}.png'), 'png', [], [])
    print(name, picture.get_width(), picture.get_height())
os.unlink(conf.name)
