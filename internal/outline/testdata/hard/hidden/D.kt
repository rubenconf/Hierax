fun Application.start() {
    routing {
        val text = "get(\"/no9\") { ${name("}")} }"
        get("/kotlin") { answer() }
    }
}
fun answer() {}
fun name(a: String) = a
