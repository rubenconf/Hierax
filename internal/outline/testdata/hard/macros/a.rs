macro_rules! listed {
    ($name:ident) => {
        #[get("/no")]
        async fn $name() { gone() }
    };
}
#[cfg(feature = "x")]
#[get("/a")]
async fn shown() -> String {
    let all = vec![made(), made()];
    format!("{}", told(all))
}
fn made() {}
fn told(a: i32) -> String { String::new() }

pub fn start() -> Router {
    let r = Router::new();
    r.route("/b", get(shown))
}
