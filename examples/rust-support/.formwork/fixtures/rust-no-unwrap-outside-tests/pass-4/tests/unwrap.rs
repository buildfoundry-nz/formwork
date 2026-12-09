#[test]
fn test_unwrap_is_allowed() {
    let value = Some(1).unwrap();
    assert_eq!(value, 1);
}
