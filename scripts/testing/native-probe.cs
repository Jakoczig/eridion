// Windows helper of g4i-native-first-launch.cjs (22 December): starts the
// real program as Explorer does, films the screen from before its first
// window, and notes every window that appears. Compiled in CI with the .NET
// Framework's own compiler (C# 5); it is not part of ERIDION.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Imaging;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;

static class Probe {
  [StructLayout(LayoutKind.Sequential)] struct RECT { public int left, top, right, bottom; }
  [StructLayout(LayoutKind.Sequential)] struct POINT { public int x, y; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr FindWindowEx(IntPtr parent, IntPtr after, string type, string title);
  [DllImport("user32.dll")] static extern IntPtr GetTopWindow(IntPtr parent);
  [DllImport("user32.dll")] static extern IntPtr GetWindow(IntPtr window, uint direction);
  delegate bool EnumProc(IntPtr window, IntPtr data);
  [DllImport("user32.dll")] static extern bool EnumThreadWindows(uint thread, EnumProc callback, IntPtr data);
  // Every window of one process, by its threads.
  static List<IntPtr> WindowsOf(Process process) {
    var list = new List<IntPtr>(); EnumProc add = (w, d) => { list.Add(w); return true; };
    try { process.Refresh(); foreach (ProcessThread t in process.Threads) EnumThreadWindows((uint)t.Id, add, IntPtr.Zero); } catch (InvalidOperationException) { } catch (System.ComponentModel.Win32Exception) { }
    GC.KeepAlive(add); return list;
  }
  static string Describe(IntPtr w) { uint owner; GetWindowThreadProcessId(w, out owner); RECT r; GetWindowRect(w, out r); return w + " " + owner + " " + Text(w, true) + " '" + Text(w, false) + "' " + IsWindowVisible(w) + " " + r.left + "," + r.top + "," + r.right + "," + r.bottom; }
  static List<IntPtr> Windows() { var list = new List<IntPtr>(); for (IntPtr w = IntPtr.Zero; list.Count < 4096 && (w = FindWindowEx(IntPtr.Zero, w, null, null)) != IntPtr.Zero;) if (IsWindowVisible(w)) list.Add(w); return list; }
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr window, StringBuilder text, int size);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr window, StringBuilder text, int size);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr window, out RECT rect);
  [DllImport("user32.dll")] static extern bool GetClientRect(IntPtr window, out RECT rect);
  [DllImport("user32.dll")] static extern bool ClientToScreen(IntPtr window, ref POINT point);
  [DllImport("user32.dll")] static extern uint GetDpiForWindow(IntPtr window);
  [DllImport("user32.dll")] static extern IntPtr SetThreadDpiAwarenessContext(IntPtr context);
  [DllImport("user32.dll")] static extern int GetSystemMetrics(int index);
  [DllImport("user32.dll", EntryPoint = "SystemParametersInfoW", SetLastError = true)] static extern bool SetParameter(uint action, uint a, IntPtr value, uint flags);
  [DllImport("user32.dll", EntryPoint = "SystemParametersInfoW", SetLastError = true)] static extern bool GetParameter(uint action, uint a, out int value, uint flags);
  [DllImport("gdi32.dll")] static extern bool BitBlt(IntPtr target, int x, int y, int w, int h, IntPtr source, int sx, int sy, uint op);
  [DllImport("user32.dll")] static extern IntPtr GetDC(IntPtr window);
  [DllImport("user32.dll")] static extern int ReleaseDC(IntPtr window, IntPtr dc);

  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  struct DEVMODE {
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string deviceName;
    public short specVersion, driverVersion, size, driverExtra; public int fields;
    public int x, y, orientation, fixedOutput; public short color, duplex, yResolution, ttOption, collate;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string formName;
    public short logPixels; public int bitsPerPel, width, height, flags, frequency, a, b, c, d, e, f, g, h;
  }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern bool EnumDisplaySettings(string device, int mode, ref DEVMODE value);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int ChangeDisplaySettings(ref DEVMODE value, uint flags);

  // The display scale of the Settings app has no documented interface; these
  // two DisplayConfig requests (-3 reads, -4 sets) are what it uses itself.
  [StructLayout(LayoutKind.Sequential)] struct PATH_SOURCE { public long adapter; public uint id, modeIndex, status; }
  [StructLayout(LayoutKind.Sequential)] struct PATH_TARGET { public long adapter; public uint id, modeIndex, technology, rotation, scaling, numerator, denominator, scanLine; public int available; public uint status; }
  [StructLayout(LayoutKind.Sequential)] struct PATH { public PATH_SOURCE source; public PATH_TARGET target; public uint flags; }
  [StructLayout(LayoutKind.Sequential, Size = 64)] struct MODE { public uint type; }
  [StructLayout(LayoutKind.Sequential, Pack = 4)] struct HEADER { public int type; public uint size; public long adapter; public uint id; }
  [StructLayout(LayoutKind.Sequential, Pack = 4)] struct GET_SCALE { public HEADER header; public int min, current, max; }
  [StructLayout(LayoutKind.Sequential, Pack = 4)] struct SET_SCALE { public HEADER header; public int relative; }
  [DllImport("user32.dll")] static extern int GetDisplayConfigBufferSizes(uint flags, out uint paths, out uint modes);
  [DllImport("user32.dll")] static extern int QueryDisplayConfig(uint flags, ref uint paths, [Out] PATH[] pathArray, ref uint modes, [Out] MODE[] modeArray, IntPtr topology);
  [DllImport("user32.dll")] static extern int DisplayConfigGetDeviceInfo(ref GET_SCALE value);
  [DllImport("user32.dll")] static extern int DisplayConfigSetDeviceInfo(ref SET_SCALE value);
  static readonly int[] Scales = { 100, 125, 150, 175, 200, 225, 250, 300, 350, 400, 450, 500 };

  static int Scale(int wanted) {
    uint paths, modes;
    if (GetDisplayConfigBufferSizes(2, out paths, out modes) != 0) { Console.WriteLine("no display paths"); return 1; }
    var p = new PATH[paths]; var m = new MODE[modes];
    int r = QueryDisplayConfig(2, ref paths, p, ref modes, m, IntPtr.Zero);
    if (r != 0 || paths == 0) { Console.WriteLine("QueryDisplayConfig " + r); return 1; }
    var g = new GET_SCALE();
    g.header.type = -3; g.header.size = (uint)Marshal.SizeOf(typeof(GET_SCALE)); g.header.adapter = p[0].source.adapter; g.header.id = p[0].source.id;
    r = DisplayConfigGetDeviceInfo(ref g);
    if (r != 0) { Console.WriteLine("DisplayConfigGetDeviceInfo " + r); return 1; }
    int recommended = -g.min; // the recommended scale's place in the list
    int at = Array.IndexOf(Scales, wanted);
    Console.WriteLine("scales " + Scales[0] + "-" + Scales[Math.Min(Scales.Length - 1, recommended + g.max)] + ", now " + Scales[recommended + g.current]);
    if (at < 0 || at - recommended > g.max) { Console.WriteLine("not offered at this resolution"); return 1; }
    var s = new SET_SCALE(); s.header = g.header; s.header.type = -4; s.header.size = (uint)Marshal.SizeOf(typeof(SET_SCALE)); s.relative = at - recommended;
    r = DisplayConfigSetDeviceInfo(ref s);
    Console.WriteLine("set " + wanted + ": " + r);
    return r == 0 ? 0 : 1;
  }

  static int Mode(int width, int height) {
    var mode = new DEVMODE(); mode.size = (short)Marshal.SizeOf(typeof(DEVMODE));
    var sizes = new List<string>();
    for (int i = 0; EnumDisplaySettings(null, i, ref mode); i++) { var v = mode.width + "x" + mode.height; if (!sizes.Contains(v)) sizes.Add(v); }
    if (!EnumDisplaySettings(null, -1, ref mode)) { Console.WriteLine("no display"); return 1; }
    Console.WriteLine("now " + mode.width + "x" + mode.height + "; offered " + string.Join(" ", sizes.ToArray()));
    mode.width = width; mode.height = height; mode.fields = 0x80000 | 0x100000;
    int r = ChangeDisplaySettings(ref mode, 0);
    Console.WriteLine("set " + width + "x" + height + ": " + r);
    return r == 0 ? 0 : 1;
  }

  static int Animations(bool on) {
    foreach (uint action in new uint[] { 0x103F, 0x1043 }) if (on || action == 0x1043) SetParameter(action, 0, new IntPtr(on ? 1 : 0), 3);
    int value; GetParameter(0x1042, 0, out value, 0);
    Console.WriteLine("client area animation " + value + ", remote session " + GetSystemMetrics(0x1000));
    return (value != 0) == on ? 0 : 1;
  }

  static string Text(IntPtr window, bool type) { var b = new StringBuilder(256); if (type) GetClassName(window, b, 256); else GetWindowText(window, b, 256); return b.ToString(); }
  static string Quote(string v) { return "\"" + v.Replace("\\", "\\\\").Replace("\"", "\\\"") + "\""; }

  // record <folder> <milliseconds> <program> [arguments]: films from shortly
  // before the program's window appears until so long after it.
  static int Record(string folder, int limit, string program, string arguments) {
    Directory.CreateDirectory(folder);
    int width = GetSystemMetrics(0), height = GetSystemMetrics(1);
    var before = new HashSet<IntPtr>(Windows());
    var seen = new Dictionary<IntPtr, string>(); var changes = new Dictionary<IntPtr, string>(); var history = new List<string>();
    ImageCodecInfo jpeg = null; foreach (var c in ImageCodecInfo.GetImageEncoders()) if (c.MimeType == "image/jpeg") jpeg = c;
    var quality = new EncoderParameters(1); quality.Param[0] = new EncoderParameter(System.Drawing.Imaging.Encoder.Quality, 88L);
    var frames = new List<MemoryStream>(); var times = new List<long>();
    var clock = Stopwatch.StartNew(); long epoch = (long)(DateTime.UtcNow - new DateTime(1970, 1, 1)).TotalMilliseconds;
    var started = Process.Start(new ProcessStartInfo(program, arguments) { UseShellExecute = true, WorkingDirectory = Path.GetTempPath() });
    int pid = started.Id; string geometry = "null"; long shown = -1;
    using (var bitmap = new Bitmap(width, height, PixelFormat.Format24bppRgb)) while (clock.ElapsedMilliseconds < (shown < 0 ? 60000 : shown + limit) && !started.HasExited) {
      long at = clock.ElapsedMilliseconds;
      var all = Windows(); var own = WindowsOf(started);
      foreach (var w in own) { var now = Describe(w); string last; if (!changes.TryGetValue(w, out last) || last != now) { changes[w] = now; history.Add(at + " " + now); } }
      foreach (var w in own) if (IsWindowVisible(w) && !all.Contains(w)) all.Add(w);
      foreach (var w in all) {
        if (before.Contains(w)) continue;
        uint owner; GetWindowThreadProcessId(w, out owner); RECT r; GetWindowRect(w, out r);
        if (!seen.ContainsKey(w)) seen[w] = "{\"at\":" + at + ",\"own\":" + (owner == pid ? "true" : "false") + ",\"class\":" + Quote(Text(w, true)) + ",\"title\":" + Quote(Text(w, false)) + ",\"width\":" + (r.right - r.left) + ",\"height\":" + (r.bottom - r.top) + "}";
        if (owner == pid && r.right - r.left > 300) { if (shown < 0) shown = at; RECT c; GetClientRect(w, out c); var o = new POINT(); ClientToScreen(w, ref o); geometry = "{\"window\":[" + r.left + "," + r.top + "," + (r.right - r.left) + "," + (r.bottom - r.top) + "],\"client\":[" + o.x + "," + o.y + "," + c.right + "," + c.bottom + "],\"dpi\":" + GetDpiForWindow(w) + "}"; }
      }
      using (var g = Graphics.FromImage(bitmap)) { IntPtr target = g.GetHdc(), screen = GetDC(IntPtr.Zero); BitBlt(target, 0, 0, width, height, screen, 0, 0, 0x40CC0020); ReleaseDC(IntPtr.Zero, screen); g.ReleaseHdc(target); }
      var stream = new MemoryStream(); bitmap.Save(stream, jpeg, quality); frames.Add(stream); times.Add(at);
      if (shown < 0 && frames.Count > 20) { frames.RemoveAt(0); times.RemoveAt(0); }
      int rest = 33 - (int)(clock.ElapsedMilliseconds - at); if (rest > 0) Thread.Sleep(rest);
    }
    var lines = new List<string>(); lines.Add("pid " + pid + " main " + started.MainWindowHandle); lines.Add("before"); foreach (var w in before) lines.Add(Describe(w));
    lines.Add("now"); foreach (var w in Windows()) lines.Add(Describe(w));
    lines.Add("z-order"); for (IntPtr w = GetTopWindow(IntPtr.Zero); w != IntPtr.Zero && lines.Count < 400; w = GetWindow(w, 2)) if (IsWindowVisible(w)) lines.Add(Describe(w));
    lines.Add("own"); foreach (var w in WindowsOf(started)) lines.Add(Describe(w));
    lines.Add("history"); lines.AddRange(history);
    File.WriteAllLines(Path.Combine(folder, "windows.txt"), lines.ToArray());
    for (int i = 0; i < frames.Count; i++) File.WriteAllBytes(Path.Combine(folder, "frame-" + i.ToString("0000") + ".jpg"), frames[i].ToArray());
    var list = new List<string>(seen.Values);
    var json = "{\"pid\":" + pid + ",\"epoch\":" + epoch + ",\"screen\":[" + width + "," + height + "],\"exited\":" + (started.HasExited ? "true" : "false") + ",\"before\":" + before.Count + ",\"geometry\":" + geometry + ",\"windows\":[" + string.Join(",", list.ToArray()) + "],\"times\":[" + string.Join(",", times.ConvertAll(t => t.ToString()).ToArray()) + "]}";
    File.WriteAllText(Path.Combine(folder, "record.json"), json);
    return 0;
  }

  // pixels <folder> x,y ...: the colour of these points in every frame.
  static int Pixels(string folder, string[] points) {
    var files = Directory.GetFiles(folder, "frame-*.jpg"); Array.Sort(files, StringComparer.Ordinal);
    var rows = new List<string>();
    foreach (var file in files) using (var b = new Bitmap(file)) {
      var row = new List<string>();
      foreach (var p in points) { var xy = p.Split(','); var c = b.GetPixel(int.Parse(xy[0]), int.Parse(xy[1])); row.Add("[" + c.R + "," + c.G + "," + c.B + "]"); }
      rows.Add("[" + string.Join(",", row.ToArray()) + "]");
    }
    Console.WriteLine("[" + string.Join(",", rows.ToArray()) + "]");
    return 0;
  }

  // ---- Windows' own dialogs, for pictures of the installer.
  delegate bool ChildProc(IntPtr window, IntPtr data);
  [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr parent, ChildProc callback, IntPtr data);
  [DllImport("user32.dll")] static extern IntPtr SendMessage(IntPtr window, uint message, IntPtr a, IntPtr b);
  [DllImport("user32.dll")] static extern bool PostMessage(IntPtr window, uint message, IntPtr a, IntPtr b);
  [DllImport("user32.dll")] static extern bool IsWindowEnabled(IntPtr window);
  [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr window);
  static IntPtr Dialog(string title) { foreach (var w in Windows()) if (Text(w, true) == "#32770" && Text(w, false).StartsWith(title)) return w; return IntPtr.Zero; }
  static IntPtr Button(IntPtr dialog, string label) {
    IntPtr found = IntPtr.Zero;
    ChildProc look = (w, d) => { if (IsWindowVisible(w) && Text(w, true) == "Button" && Text(w, false).Replace("&", "") == label) { found = w; return false; } return true; };
    EnumChildWindows(dialog, look, IntPtr.Zero); GC.KeepAlive(look); return found;
  }
  static int Ui(string what, string title, string value) {
    for (var clock = Stopwatch.StartNew(); clock.ElapsedMilliseconds < 120000; Thread.Sleep(150)) {
      var w = Dialog(title); if (w == IntPtr.Zero) { if (what == "gone") return 0; continue; }
      if (what == "shot") {
        SetForegroundWindow(w); Thread.Sleep(500); RECT r; GetWindowRect(w, out r); int width = r.right - r.left, height = r.bottom - r.top;
        using (var b = new Bitmap(width, height, PixelFormat.Format24bppRgb)) { using (var g = Graphics.FromImage(b)) { IntPtr target = g.GetHdc(), screen = GetDC(IntPtr.Zero); BitBlt(target, 0, 0, width, height, screen, r.left, r.top, 0x40CC0020); ReleaseDC(IntPtr.Zero, screen); g.ReleaseHdc(target); } b.Save(value, ImageFormat.Png); }
        return 0;
      }
      if (what == "click" || what == "wait") {
        var button = Button(w, value); if (button == IntPtr.Zero || !IsWindowEnabled(button)) continue;
        if (what == "click") PostMessage(button, 0x00F5, IntPtr.Zero, IntPtr.Zero); // BM_CLICK
        Thread.Sleep(400); return 0;
      }
    }
    Console.WriteLine("not found: " + what + " " + title + " " + value); return 1;
  }

  static int Main(string[] args) {
    SetThreadDpiAwarenessContext(new IntPtr(-4));
    switch (args.Length > 0 ? args[0] : "") {
      case "animations": return Animations(args[1] == "on");
      case "ui": return Ui(args[1], args[2], args.Length > 3 ? args[3] : "");
      case "mode": return Mode(int.Parse(args[1]), int.Parse(args[2]));
      case "scale": return Scale(int.Parse(args[1]));
      case "pixels": { var points = new string[args.Length - 2]; Array.Copy(args, 2, points, 0, points.Length); return Pixels(args[1], points); }
      case "record": return Record(args[1], int.Parse(args[2]), args[3], args.Length > 4 ? "\"" + string.Join("\" \"", args, 4, args.Length - 4) + "\"" : "");
    }
    return 2;
  }
}
