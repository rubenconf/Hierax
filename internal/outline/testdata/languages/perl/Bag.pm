package Shop::Bag;
use Shop::Tax qw(rate);
use Shop::Joiner;

sub all { return rate(1, 2) . join(',', 1, 2); }

sub made { return Tax::rate(1); }

package Shop::Joiner;

sub join { return 1; }
