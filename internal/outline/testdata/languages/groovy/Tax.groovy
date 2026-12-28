package shop

class Base {
    boolean baseReady() { true }
}

class Rates {
    static int rate(int x) { roundUp x }

    static int roundUp(int x) { x }
}

class Tax {
    int exempt(int x) { x }
}

class Tools {
    static int check(int x) { x }

    static int describe(int x) { x }
}
