// fn render() {}
/// struct Palette;
/* enum Tone { Other } /* trait Convert {} */ still comment */
const TEXT: &str = r#"fn render() {} struct Palette; impl Palette {}"#;
macro_rules! generated {
    () => { fn render() {} struct Palette; };
}
generated!(fn render());
generated! { enum Tone { Generated } }
impl Other {
    fn render() {}
    type Alias = usize;
    const LIMIT: usize = 1;
}
fn make() -> impl Display { Other }
const fn compute() {}
