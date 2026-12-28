#[get("/c")]
async fn listed<F: Fn(i32) -> Vec<Vec<i32>>, T>(run: F) -> Result<Vec<Option<T>>, E> where T: Into<Box<dyn Send>> {
    turned::<Vec<Vec<T>>>()
}
fn turned<T>() -> T { panic!() }
