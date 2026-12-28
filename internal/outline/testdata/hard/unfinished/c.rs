#[get("/e")]
async fn listed() -> String { told() }

fn told() -> String { String::new() }

#[post("/f")]
async fn half() -> String { told(
