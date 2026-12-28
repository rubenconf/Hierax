#[get("/c")]
async fn outer_c() -> String {
    fn helper() -> String { deepest() }
    helper()
}
fn deepest() -> String { String::new() }
