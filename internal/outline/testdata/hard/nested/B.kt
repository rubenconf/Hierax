class B {
    fun outer() {
        fun local() { last() }
        local()
    }
    fun last() {}
}
