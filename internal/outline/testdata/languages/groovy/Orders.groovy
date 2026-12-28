package shop

class Orders extends Base {
    Tax tax

    // ghost(1) is only a comment
    def save(list) {
        println "ghost(1) and ${price(2)}"
        total(list)
    }

    int total(list) {
        list.collect { x -> price(x) }.sum() + Rates.rate(1)
    }

    def price(x) { x * 2 }

    def check() {
        tax.exempt(3)
        baseReady()
    }

    def ghost(x) { x }
}
