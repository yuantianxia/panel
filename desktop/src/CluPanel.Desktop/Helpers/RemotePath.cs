namespace CluPanel.Desktop.Helpers;

public static class RemotePath
{
    public static string Normalize(string? path)
    {
        path = (path ?? "").Replace('\\', '/').Trim();
        if (path.Length == 0) return "/";
        bool absolute = path.StartsWith('/');
        var parts = path.Split('/', StringSplitOptions.RemoveEmptyEntries);
        var stack = new List<string>();
        foreach (var part in parts)
        {
            if (part == ".") continue;
            if (part == "..")
            {
                if (stack.Count > 0) stack.RemoveAt(stack.Count - 1);
                continue;
            }
            stack.Add(part);
        }
        var joined = string.Join('/', stack);
        return absolute ? "/" + joined : (joined.Length == 0 ? "." : joined);
    }

    public static string Combine(string? dir, string name)
    {
        dir = (dir ?? "/").Replace('\\', '/');
        name = (name ?? "").Replace('\\', '/').Trim('/');
        if (dir.Length == 0) dir = "/";
        if (name.Length == 0) return Normalize(dir);
        return Normalize(dir.TrimEnd('/') + "/" + name);
    }

    public static string Parent(string? path)
    {
        path = Normalize(path);
        if (path == "/") return "/";
        var trimmed = path.TrimEnd('/');
        var idx = trimmed.LastIndexOf('/');
        if (idx <= 0) return "/";
        return trimmed[..idx];
    }

    public static string FileName(string? path)
    {
        path = (path ?? "").Replace('\\', '/').TrimEnd('/');
        var idx = path.LastIndexOf('/');
        return idx < 0 ? path : path[(idx + 1)..];
    }

    public static string[] Segments(string? path)
    {
        path = Normalize(path);
        if (path == "/") return Array.Empty<string>();
        return path.Trim('/').Split('/', StringSplitOptions.RemoveEmptyEntries);
    }

    /// <summary>计算根路径到目标路径的分段前缀链（用于面包屑导航）。</summary>
    public static IEnumerable<string> BreadcrumbPaths(string? path)
    {
        var normalized = Normalize(path);
        yield return "/";
        var current = "";
        foreach (var seg in Segments(normalized))
        {
            current += "/" + seg;
            yield return current;
        }
    }

    public static bool IsChildOf(string child, string parent)
    {
        child = Normalize(child);
        parent = Normalize(parent);
        if (parent == "/") return child.StartsWith("/", StringComparison.Ordinal);
        return child.StartsWith(parent.TrimEnd('/') + "/", StringComparison.Ordinal);
    }
}
