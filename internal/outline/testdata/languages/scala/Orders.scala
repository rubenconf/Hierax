package shop

class Orders(tax: Tax) extends Base {
  // ghost(1) is only a comment
  def save(list: List[Int]): Int = {
    println(s"ghost(1) and ${price(2)}")
    total(list)
  }

  def total(list: List[Int]): Int =
    list.map(x => price(x)).sum + Rates.rate(1)

  def price[T](x: T): T = x

  def check(): Boolean = {
    def inner(y: Int) = price[Int](y)
    inner(1)
    tax.exempt(3)
    baseReady()
  }

  def ghost(x: Int) = x
}
