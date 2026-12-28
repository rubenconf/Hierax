module Shop
  class Orders < Base
    def initialize(tax)
      @tax = Tax.new
    end

    # ghost(1) is only a comment
    def save(list)
      puts "ghost(1) and #{price 2}"
      total list
    end

    def total(list)
      list.map { |x| price(x) }.sum + Tax.rate(1)
    end

    def price(x) = x * 2

    def self.open
      new(1).save []
    end

    def check
      ready? && price(1)
      @tax.exempt 3
    end

    def ready?
      base_ready
    end

    def ghost(x)
      x
    end
  end
end
