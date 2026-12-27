//! MIET academic study group (`study_group`) prefix parsing, color palette, and scoreboard team IDs.
//!
//! Group prefixes cover all 31 active prefixes from the official MIET schedule
//! (`https://miet.ru/schedule/groups`, 343 groups as of 2026), matching across all courses
//! (1X–4X), master's (`М`), evening (`В`), and vocational (`-24-`, `-25-`, `-26-`) suffixes.

use std::collections::HashMap;

/// 24-bit RGB color independent of `pumpkin-plugin-api` so this module can be unit-tested natively.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Rgb {
    pub r: u8,
    pub g: u8,
    pub b: u8,
}

impl Rgb {
    pub const fn new(r: u8, g: u8, b: u8) -> Self {
        Self { r, g, b }
    }

    /// Parses `#RRGGBB` or `RRGGBB` hex color strings (case-insensitive).
    pub fn parse_hex(input: &str) -> Option<Self> {
        let hex = input.trim().strip_prefix('#').unwrap_or(input.trim());
        if hex.len() != 6 || !hex.is_ascii() {
            return None;
        }
        let r = u8::from_str_radix(&hex[0..2], 16).ok()?;
        let g = u8::from_str_radix(&hex[2..4], 16).ok()?;
        let b = u8::from_str_radix(&hex[4..6], 16).ok()?;
        Some(Self { r, g, b })
    }
}

/// Signature palette by university / affiliation:
/// - All MIET academic groups + "МИЭТ" -> Blue (#4C8DFF)
/// - All Central University groups ("ЦУ", "ЦУ-24", "ЦУ-25М", "CU") -> Black (#141418)
/// - Non-students ("Безработный", "Гость", "Unemployed", "Guest") -> Gray (#9E9E9E)
const MIET_BLUE: Rgb = Rgb::new(0x4C, 0x8D, 0xFF);
const CU_BLACK: Rgb = Rgb::new(0x14, 0x14, 0x18);
const UNEMPLOYED_GRAY: Rgb = Rgb::new(0x9E, 0x9E, 0x9E);

const DEFAULT_GROUP_COLORS: &[(&str, Rgb)] = &[
    // All MIET academic prefixes (31 official schedule prefixes + general MIET tag) -> Blue
    ("МИЭТ", MIET_BLUE),
    ("MIET", MIET_BLUE),
    ("ИКТ", MIET_BLUE),
    ("РТ", MIET_BLUE),
    ("ЭН", MIET_BLUE),
    ("КТ", MIET_BLUE),
    ("НМ", MIET_BLUE),
    ("МТ", MIET_BLUE),
    ("ПИН", MIET_BLUE),
    ("ИВТ", MIET_BLUE),
    ("П", MIET_BLUE),
    ("ПМ", MIET_BLUE),
    ("ИБ", MIET_BLUE),
    ("НБ", MIET_BLUE),
    ("УТС", MIET_BLUE),
    ("БТС", MIET_BLUE),
    ("ТБ", MIET_BLUE),
    ("Д", MIET_BLUE),
    ("ИТД", MIET_BLUE),
    ("Л", MIET_BLUE),
    ("М", MIET_BLUE),
    ("ПСИ", MIET_BLUE),
    ("ИН", MIET_BLUE),
    ("МК", MIET_BLUE),
    ("УИС", MIET_BLUE),
    ("УК", MIET_BLUE),
    ("ИС", MIET_BLUE),
    ("ТЭ", MIET_BLUE),
    ("ТЭС", MIET_BLUE),
    ("РУП", MIET_BLUE),
    ("ЮР", MIET_BLUE),
    ("КОЛЛЕДЖ", MIET_BLUE),
    ("АСПИРАНТУРА", MIET_BLUE),
    // Central University (ЦУ) -> Black
    ("ЦУ", CU_BLACK),
    ("CU", CU_BLACK),
    // Non-students / Guests -> Gray
    ("БЕЗРАБОТНЫЙ", UNEMPLOYED_GRAY),
    ("UNEMPLOYED", UNEMPLOYED_GRAY),
    ("ГОСТЬ", UNEMPLOYED_GRAY),
    ("GUEST", UNEMPLOYED_GRAY),
    ("ДРУГ", UNEMPLOYED_GRAY),
    ("FRIEND", UNEMPLOYED_GRAY),
    // Optional staff/special overrides
    ("VIP", Rgb::new(0xFF, 0xB7, 0x03)),
    ("ADMIN", Rgb::new(0xFF, 0x55, 0x55)),
];

/// Returns true when the resolved RGB color is very dark (e.g. CU black) so renderers can
/// pair it with bright brackets and bold text for crisp readability on dark overlays.
pub const fn is_dark_color(c: Rgb) -> bool {
    (c.r as u16 + c.g as u16 + c.b as u16) < 120
}

/// Fallback color for any unknown/unlisted tag -> neutral gray.
const FALLBACK_COLOR: Rgb = UNEMPLOYED_GRAY;

/// Extracts the leading alphabetic direction prefix from a study group name in uppercase.
///
/// Examples:
/// - `"ИКТ-21"` -> `"ИКТ"`
/// - `"ИКТ-43М"` -> `"ИКТ"`
/// - `"ИС-24-31О"` -> `"ИС"`
/// - `"Аспирантура 14"` -> `"АСПИРАНТУРА"`
/// - `"Колледж 2"` -> `"КОЛЛЕДЖ"`
pub fn extract_prefix(study_group: &str) -> String {
    let trimmed = study_group.trim();
    let prefix: String = trimmed
        .chars()
        .take_while(|c| c.is_alphabetic())
        .collect();
    prefix.to_uppercase()
}

/// Resolves the RGB color for a study group, checking user overrides first, then the built-in
/// MIET direction palette, and finally a deterministic fallback color.
///
/// Overrides in `config.toml` may match either the exact group (`"ИКТ-21"`) or the prefix (`"ИКТ"`),
/// case-insensitively.
pub fn resolve_group_color(study_group: &str, overrides: &HashMap<String, String>) -> Rgb {
    let exact_upper = study_group.trim().to_uppercase();
    let prefix = extract_prefix(study_group);

    // 1. Exact group override (e.g. "ИКТ-21" = "#00FFFF")
    if let Some(rgb) = find_override(&exact_upper, overrides) {
        return rgb;
    }

    // 2. Prefix override (e.g. "ИКТ" = "#5588FF")
    if !prefix.is_empty() {
        if let Some(rgb) = find_override(&prefix, overrides) {
            return rgb;
        }
    }

    // 3. Built-in MIET palette by prefix
    if let Some((_, rgb)) = DEFAULT_GROUP_COLORS.iter().find(|(k, _)| *k == prefix) {
        return *rgb;
    }

    // 4. Neutral gray fallback for any unknown/unlisted tag
    FALLBACK_COLOR
}

fn find_override(needle_upper: &str, overrides: &HashMap<String, String>) -> Option<Rgb> {
    for (k, v) in overrides {
        if k.trim().to_uppercase() == needle_upper {
            if let Some(rgb) = Rgb::parse_hex(v) {
                return Some(rgb);
            }
        }
    }
    None
}

/// Builds a clean, deterministic ASCII scoreboard team name for a study group.
///
/// Prefix is `oa_` so all plugin-managed teams are easily identifiable and naturally sorted by
/// direction + group number in Minecraft's tab list.
pub fn team_name_for_group(study_group: &str) -> String {
    let trimmed = study_group.trim();
    let mut slug = String::from("oa_");
    let mut last_sep = true;

    for ch in trimmed.chars() {
        if ch.is_ascii_alphanumeric() {
            slug.push(ch.to_ascii_lowercase());
            last_sep = false;
        } else if let Some(lat) = translit_cyrillic(ch) {
            slug.push_str(lat);
            last_sep = false;
        } else if !last_sep {
            slug.push('_');
            last_sep = true;
        }
    }

    while slug.ends_with('_') {
        slug.pop();
    }

    if slug.len() > 28 {
        slug.truncate(22);
        let hash = fnv1a_32(trimmed.as_bytes()) & 0xFFFF;
        slug.push_str(&format!("_{hash:04x}"));
    }

    if slug == "oa" {
        let hash = fnv1a_32(trimmed.as_bytes());
        return format!("oa_{hash:08x}");
    }

    slug
}

fn translit_cyrillic(ch: char) -> Option<&'static str> {
    let lower = ch.to_lowercase().next()?;
    let mapped = match lower {
        'а' => "a",
        'б' => "b",
        'в' => "v",
        'г' => "g",
        'д' => "d",
        'е' | 'ё' => "e",
        'ж' => "zh",
        'з' => "z",
        'и' | 'й' => "i",
        'к' => "k",
        'л' => "l",
        'м' => "m",
        'н' => "n",
        'о' => "o",
        'п' => "p",
        'р' => "r",
        'с' => "s",
        'т' => "t",
        'у' => "u",
        'ф' => "f",
        'х' => "h",
        'ц' => "c",
        'ч' => "ch",
        'ш' => "sh",
        'щ' => "sch",
        'ы' => "y",
        'э' => "e",
        'ю' => "yu",
        'я' => "ya",
        'ъ' | 'ь' => "",
        _ => return None,
    };
    Some(mapped)
}

fn fnv1a_32(bytes: &[u8]) -> u32 {
    let mut hash: u32 = 0x811c_9dc5;
    for &b in bytes {
        hash ^= u32::from(b);
        hash = hash.wrapping_mul(0x0100_0193);
    }
    hash
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn extracts_prefixes_across_all_miet_formats() {
        assert_eq!(extract_prefix("ИКТ-11"), "ИКТ");
        assert_eq!(extract_prefix("ИКТ-43"), "ИКТ");
        assert_eq!(extract_prefix("ИКТ-21М"), "ИКТ");
        assert_eq!(extract_prefix("икт-32"), "ИКТ");
        assert_eq!(extract_prefix("ПИН-47"), "ПИН");
        assert_eq!(extract_prefix("Д-11МВ"), "Д");
        assert_eq!(extract_prefix("ИС-24-31О"), "ИС");
        assert_eq!(extract_prefix("РУП-26-11С"), "РУП");
        assert_eq!(extract_prefix("Аспирантура 27"), "АСПИРАНТУРА");
        assert_eq!(extract_prefix("Колледж 3"), "КОЛЛЕДЖ");
    }

    #[test]
    fn resolves_university_and_unemployed_colors() {
        let empty = HashMap::new();
        for g in ["МИЭТ", "ИКТ-11", "ИКТ-43", "ПИН-21", "ИВТ-32", "ЭН-11М"] {
            assert_eq!(resolve_group_color(g, &empty), MIET_BLUE, "MIET group {g}");
        }
        for g in ["ЦУ", "ЦУ-24", "ЦУ-25М", "CU-24"] {
            let c = resolve_group_color(g, &empty);
            assert_eq!(c, CU_BLACK, "CU group {g}");
            assert!(is_dark_color(c));
        }
        for g in ["Безработный", "Гость", "Неизвестный"] {
            assert_eq!(resolve_group_color(g, &empty), UNEMPLOYED_GRAY, "gray tag {g}");
        }
    }

    #[test]
    fn covers_all_31_miet_schedule_prefixes() {
        let all_prefixes = [
            "Аспирантура 11",
            "БТС-11",
            "Д-21",
            "ИБ-31",
            "ИВТ-41",
            "ИКТ-21",
            "ИН-11",
            "ИС-24-31О",
            "ИТД-12",
            "КТ-31",
            "Колледж 1",
            "Л-22",
            "М-14",
            "МК-11",
            "МТ-41",
            "НБ-51",
            "НМ-21",
            "П-33",
            "ПИН-45",
            "ПМ-12",
            "ПСИ-21",
            "РТ-42",
            "РУП-26-11О",
            "ТБ-11",
            "ТЭ-25-21О",
            "ТЭС-26-11О",
            "УИС-11М",
            "УК-21М",
            "УТС-32",
            "ЭН-46",
            "ЮР-26-11О",
        ];
        for g in all_prefixes {
            let p = extract_prefix(g);
            assert!(
                DEFAULT_GROUP_COLORS.iter().any(|(k, _)| *k == p),
                "missing default color for prefix {p} (from {g})"
            );
        }
    }

    #[test]
    fn supports_config_overrides_by_prefix_and_exact_group() {
        let mut overrides = HashMap::new();
        overrides.insert("икт".to_string(), "#112233".to_string());
        overrides.insert("ИКТ-21".to_string(), "AABBCC".to_string());

        assert_eq!(
            resolve_group_color("ИКТ-11", &overrides),
            Rgb::new(0x11, 0x22, 0x33)
        );
        assert_eq!(
            resolve_group_color("ИКТ-21", &overrides),
            Rgb::new(0xAA, 0xBB, 0xCC)
        );
    }

    #[test]
    fn generates_safe_ascii_team_names() {
        assert_eq!(team_name_for_group("ИКТ-21"), "oa_ikt_21");
        assert_eq!(team_name_for_group("ПИН-11М"), "oa_pin_11m");
        assert_eq!(team_name_for_group("ИС-24-31О"), "oa_is_24_31o");
        let asp = team_name_for_group("Аспирантура 14");
        assert!(asp.is_ascii());
        assert!(asp.starts_with("oa_"));
        assert!(asp.len() <= 28);
    }
}
