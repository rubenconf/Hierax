var app = WebApplication.Create();
var request = app.MapGroup("/seven");
request.MapGet("/eight", Eight);
app.MapGroup("/nine").MapGroup("/ten").MapPost("/eleven", Eleven);
var both = app.MapGroup("/a").RequireAuthorization().MapGroup("/b");
both.MapPut("/c", Eight);
static string Eight() => "8";
static string Eleven() => "11";
