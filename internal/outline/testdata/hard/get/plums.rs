#[get("/plums")]
async fn get() -> String { find() }

fn find() -> String { String::new() }
