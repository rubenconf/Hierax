package shop

trait Base:
  def baseReady(): Boolean = true

object Rates:
  def rate(x: Int): Int = roundUp(x)

  def roundUp(x: Int): Int = x

class Tax:
  def exempt(x: Int): Int = x

object Shelf:
  def apply(): Tax = Tax()

  def first(): Int = Tax().exempt(1)

object Far:
  def nonZero(x: Int): Int = x

object Near:
  def look(list: List[Int]): Int = list.head.nonZero(1)
