class Base
  def base_ready
    true
  end
end

class Tax
  def self.rate(x)
    round_up x
  end

  def self.round_up(x)
    x
  end

  def exempt(x)
    x
  end
end

def start
  Shop::Orders.open
end

module Finder
  def find_it(x)
    x
  end
end

class Buyer < Base
  include Finder

  def pay(tax, bag)
    find_it 1
    tax.exempt 2
    bag.empty?
    bag.half_price
  end
end

class Seller < Base
  def find_it(x)
    x
  end

  def empty?
    true
  end

  def half_price
    1
  end
end

class << Shop.settings
  def label
    1
  end
end

class Card
  class << self
    def open_all
      made
    end

    def made
      1
    end
  end

  def show
    label
    Card.open_all
  end
end
