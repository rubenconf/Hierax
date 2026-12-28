package Shop::Orders;
use strict;
use Shop::Tax;

# ghost(1) is only a comment
sub save {
    my ($self, @list) = @_;
    print "ghost(1)\n";
    price(2);
    return $self->total(@list);
}

sub total {
    my ($self, @list) = @_;
    my @all = map { price($_) } @list;
    return Shop::Tax::rate(1, @all);
}

sub price {
    my $x = shift;
    return $x * 2;
}

sub check {
    my $self = shift;
    return Shop::Tax->exempt(3) if &ready(1);
}

sub ready { return price 1; }

sub ghost { return 1 }

1;

__END__
sub late { ghost(1) }
