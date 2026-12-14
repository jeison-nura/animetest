use crate::domain::{CatalogEntry, CatalogError};

use super::CatalogRepository;

pub async fn get_entry(
    repository: &dyn CatalogRepository,
    id: i64,
) -> Result<CatalogEntry, CatalogError> {
    repository.entry(id).await?.ok_or(CatalogError::NotFound)
}

const MAX_IDS: usize = 100;

/// Unknown ids are left out of the result.
pub async fn get_entries(
    repository: &dyn CatalogRepository,
    raw_ids: &str,
) -> Result<Vec<CatalogEntry>, CatalogError> {
    repository.entries(parse_ids(raw_ids)?).await
}

fn parse_ids(raw: &str) -> Result<Vec<i64>, CatalogError> {
    let invalid = || CatalogError::InvalidInput("ids must be 1 to 100 positive integers".into());
    let mut ids = raw
        .split(',')
        .map(|id| id.parse::<i64>().ok().filter(|id| *id > 0))
        .collect::<Option<Vec<_>>>()
        .ok_or_else(invalid)?;
    if ids.len() > MAX_IDS {
        return Err(invalid());
    }
    ids.sort_unstable();
    ids.dedup();
    Ok(ids)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_a_bounded_list_of_ids() {
        assert_eq!(parse_ids("3,1,3").unwrap(), vec![1, 3]);
        let too_many = (1..=101)
            .map(|id| id.to_string())
            .collect::<Vec<_>>()
            .join(",");
        for bad in ["", "a", "1,,2", "0", "-4", too_many.as_str()] {
            assert!(parse_ids(bad).is_err(), "{bad:?} must be rejected");
        }
    }
}
