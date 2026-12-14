use serde::{Deserialize, Serialize};

use super::CatalogError;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum EntryKind {
    Anime,
    Manga,
}

impl EntryKind {
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::Anime => "anime",
            Self::Manga => "manga",
        }
    }

    pub fn parse(value: &str) -> Option<Self> {
        match value {
            "anime" => Some(Self::Anime),
            "manga" => Some(Self::Manga),
            _ => None,
        }
    }
}

impl Serialize for EntryKind {
    fn serialize<S>(&self, serializer: S) -> Result<S::Ok, S::Error>
    where
        S: serde::Serializer,
    {
        serializer.serialize_str(self.as_str())
    }
}

impl<'de> Deserialize<'de> for EntryKind {
    fn deserialize<D>(deserializer: D) -> Result<Self, D::Error>
    where
        D: serde::Deserializer<'de>,
    {
        let value = String::deserialize(deserializer)?;
        Self::parse(&value).ok_or_else(|| {
            serde::de::Error::invalid_value(serde::de::Unexpected::Str(&value), &"anime or manga")
        })
    }
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct CatalogEntry {
    pub id: i64,
    pub kind: EntryKind,
    pub slug: String,
    pub title: String,
    pub description: Option<String>,
    pub year: i32,
    #[serde(with = "rust_decimal::serde::float")]
    pub rating: rust_decimal::Decimal,
    #[serde(rename = "episodes", skip_serializing_if = "Option::is_none")]
    pub episode_count: Option<i32>,
    #[serde(rename = "chapters", skip_serializing_if = "Option::is_none")]
    pub chapter_count: Option<i32>,
    pub color: String,
    pub is_new: bool,
    pub related_id: Option<i64>,
    pub genres: Vec<String>,
}

/// What an admin sends to create or replace a title. Episodes and chapters are
/// counts: the catalog has no per-episode records.
#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct EntryInput {
    pub kind: EntryKind,
    pub slug: String,
    pub title: String,
    pub description: Option<String>,
    pub year: i32,
    #[serde(with = "rust_decimal::serde::float")]
    pub rating: rust_decimal::Decimal,
    pub episodes: Option<i32>,
    pub chapters: Option<i32>,
    pub color: String,
    #[serde(default)]
    pub is_new: bool,
    pub related_id: Option<i64>,
    #[serde(default)]
    pub genres: Vec<String>,
}

impl EntryInput {
    /// Trims the free text and rejects what the database or the web cannot take.
    pub fn validated(mut self) -> Result<Self, CatalogError> {
        let invalid = |message: &str| Err(CatalogError::InvalidInput(message.into()));
        let length = |text: &str| text.chars().count();

        self.title = self.title.trim().to_owned();
        self.description = self
            .description
            .map(|text| text.trim().to_owned())
            .filter(|text| !text.is_empty());
        for genre in &mut self.genres {
            *genre = genre.trim().to_owned();
        }
        self.genres.sort();
        self.genres.dedup();

        let slug_char = |c: char| c.is_ascii_lowercase() || c.is_ascii_digit() || c == '-';
        if !(1..=100).contains(&self.slug.len()) || !self.slug.chars().all(slug_char) {
            return invalid("slug takes 1 to 100 of a-z, 0-9 and -");
        }
        if !(1..=200).contains(&length(&self.title)) {
            return invalid("title takes 1 to 200 characters");
        }
        if self.description.as_deref().map_or(0, length) > 4000 {
            return invalid("description takes up to 4000 characters");
        }
        if !(1900..=2100).contains(&self.year) {
            return invalid("year must be between 1900 and 2100");
        }
        // The column is numeric(3,1): more decimals would be rounded silently.
        if self.rating < 0.into() || self.rating > 10.into() || self.rating.normalize().scale() > 1
        {
            return invalid("rating goes from 0 to 10 with one decimal");
        }
        // The web puts the colour inside a style, so only a plain hex value goes in.
        let hex = self.color.strip_prefix('#').unwrap_or_default();
        if hex.len() != 6 || !hex.chars().all(|c| c.is_ascii_hexdigit()) {
            return invalid("color must look like #rrggbb");
        }
        let (own, other) = match self.kind {
            EntryKind::Anime => (self.episodes, self.chapters),
            EntryKind::Manga => (self.chapters, self.episodes),
        };
        if !own.is_some_and(|count| (1..=10_000).contains(&count)) || other.is_some() {
            return invalid("anime takes episodes and manga takes chapters, from 1 to 10000");
        }
        if self.genres.len() > 10 || self.genres.iter().any(|g| !(1..=40).contains(&length(g))) {
            return invalid("up to 10 genres of 1 to 40 characters");
        }
        Ok(self)
    }
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct HeroSlide {
    pub id: i64,
    pub catalog_id: i64,
    pub title: String,
    pub subtitle: String,
    pub description: String,
    pub genres: Vec<String>,
    pub rating: String,
    pub episodes: i32,
    pub palette: Palette,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Palette {
    pub from: String,
    pub to: String,
    pub accent: String,
    pub text_accent: String,
}

#[derive(Debug, Clone, Copy)]
pub struct Pagination {
    pub limit: i64,
    pub offset: i64,
}

impl Pagination {
    pub fn new(page: i64, limit: i64) -> Self {
        Self {
            limit,
            offset: (page.max(1) - 1) * limit,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    // Field names and types the web client reads (mnglib/src/entities/catalog).
    #[test]
    fn entry_serializes_the_web_contract() {
        let entry = CatalogEntry {
            id: 7,
            kind: EntryKind::Manga,
            slug: "berserk".into(),
            title: "Berserk".into(),
            description: None,
            year: 1989,
            rating: rust_decimal::Decimal::new(94, 1),
            episode_count: None,
            chapter_count: Some(374),
            color: "#000000".into(),
            is_new: false,
            related_id: None,
            genres: vec![],
        };

        let json = serde_json::to_value(entry).unwrap();

        assert_eq!(json["rating"], serde_json::json!(9.4));
        assert_eq!(json["chapters"], serde_json::json!(374));
        // The web tells manga from anime by which key exists.
        assert!(json.get("episodes").is_none());
    }
}
