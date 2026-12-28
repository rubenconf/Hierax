/* one /* two */ #[get("/no7")] async fn gone() {} */
const HELP: &str = r#"#[get("/no8")] async fn fake() {}"#;

#[get("/rust")]
async fn seen<'a>() -> &'a str { "}" }
