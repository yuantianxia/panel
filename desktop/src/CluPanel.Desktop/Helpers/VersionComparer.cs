using System.Globalization;

namespace CluPanel.Desktop.Helpers;

public static class VersionComparer
{
    /// <summary>宽松语义化版本比较（支持 v3.0.1、3.0.0-beta.1 等），返回正数表示 left 更新。</summary>
    public static int Compare(string? left, string? right)
    {
        var (lNums, lPre) = Parse(left);
        var (rNums, rPre) = Parse(right);
        for (int i = 0; i < 4; i++)
        {
            var lv = i < lNums.Length ? lNums[i] : 0;
            var rv = i < rNums.Length ? rNums[i] : 0;
            if (lv != rv) return lv.CompareTo(rv);
        }
        if (lPre.Length == 0 && rPre.Length == 0) return 0;
        if (lPre.Length == 0) return 1;
        if (rPre.Length == 0) return -1;
        return string.Compare(lPre, rPre, StringComparison.OrdinalIgnoreCase);
    }

    private static (int[] Nums, string Pre) Parse(string? raw)
    {
        var s = (raw ?? "").Trim().TrimStart('v', 'V');
        var plus = s.IndexOf('+');
        if (plus >= 0) s = s[..plus];
        string pre = "";
        var dash = s.IndexOf('-');
        if (dash >= 0) { pre = s[(dash + 1)..]; s = s[..dash]; }
        var nums = s.Split('.', StringSplitOptions.RemoveEmptyEntries)
            .Select(p => int.TryParse(p, NumberStyles.Integer, CultureInfo.InvariantCulture, out var n) ? n : 0)
            .ToArray();
        return (nums, pre);
    }
}
