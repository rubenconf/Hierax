package schema

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func said(tables []Table) string {
	all := []string{}
	for _, t := range tables {
		cs := []string{}
		for _, c := range t.Columns {
			s := c.Name
			if c.Key {
				s += "!"
			}
			if c.To != "" {
				s += map[bool]string{true: "~>", false: "->"}[c.Inferred] + c.To
			}
			if c.Many {
				s += "*"
			}
			cs = append(cs, s)
		}
		all = append(all, fmt.Sprintf("%s(%s)", t.Name, strings.Join(cs, " ")))
	}
	return strings.Join(all, " ")
}

func TestRead(t *testing.T) {
	for name, x := range map[string]struct {
		files map[string]string
		want  string
	}{
		"Laravel, step by step": {map[string]string{
			"database/migrations/1_a.php": `<?php Schema::create('users', function ($table) { $table->id(); $table->string('nick'); $table->string('old'); $table->timestamps(); });
				Schema::create('notes', function ($table) { $table->increments('id'); $table->foreignId('user_id')->constrained(); $table->integer('writer')->unsigned();
				$table->foreignIdFor(Tag::class)->constrained(); $table->morphs('about'); $table->foreign('writer')->references('id')->on('users'); });
				Schema::create('tags', function ($table) { $table->id(); }); Schema::create('gone', function ($table) { $table->id(); });`,
			"database/migrations/2_b.php": `<?php function up() { Schema::table('users', function ($table) { $table->dropColumn(['old']); $table->renameColumn('nick', 'name'); $table->renameColumn('other', 'code'); $table->primary('name'); }); Schema::drop('gone'); }
				function down() { Schema::drop('users'); }`,
		}, "notes(id! user_id->users writer->users tag_id->tags about_type about_id) tags(id!) users(id! name! created_at updated_at code)"},
		"SQL": {map[string]string{
			"1.up.sql":   "-- a; comment\nCREATE TABLE IF NOT EXISTS public.\"user\" (id serial PRIMARY KEY, mail varchar(20) NOT NULL);\nCREATE TABLE post (id int, author int REFERENCES \"user\" (id), user_id int, PRIMARY KEY (id));",
			"2.up.sql":   "ALTER TABLE post ADD COLUMN title text, DROP COLUMN author; ALTER TABLE \"user\" RENAME COLUMN mail TO email; ALTER TABLE post ADD CONSTRAINT x FOREIGN KEY (user_id) REFERENCES \"user\"(id);",
			"2.down.sql": "DROP TABLE post;",
		}, "post(id! user_id->user title) user(id! email)"},
		"Prisma, with its SQL ignored": {map[string]string{
			"schema.prisma": "model User {\n id Int @id\n posts Post[]\n @@map(\"users\")\n}\nmodel Post {\n id Int @id\n authorId Int @map(\"author_id\")\n author User @relation(fields: [authorId], references: [id])\n tags Tag[]\n}\nmodel Tag {\n name String @id\n posts Post[]\n}",
			"m.sql":         "CREATE TABLE other (id int);",
		}, "Post(id! author_id->users tags->Tag*) Tag(name!) users(id!)"},
		"Django": {map[string]string{"shop/models.py": "class Base(models.Model):\n    made = models.DateField()\n    class Meta:\n        abstract = True\n\nclass Order(Base):\n    owner = models.ForeignKey(User, on_delete=models.CASCADE)\n    parent = models.ForeignKey('self', null=True)\n    tags = models.ManyToManyField(\"shop.Tag\")\n\nclass Tag(models.Model):\n    name = models.CharField(\n        max_length=3)\n"},
			"auth_user() shop_order(id! made owner_id->auth_user parent_id->shop_order tags->shop_tag*) shop_tag(id! name)"},
		"SQLAlchemy and SQLModel": {map[string]string{"a.py": "class User(Base):\n    __tablename__ = 'users'\n    id = Column(Integer, primary_key=True)\n    boss: Mapped[int] = mapped_column(ForeignKey('users.id'))\n    all = relationship('Item')\n\nclass Item(SQLModel, table=True):\n    id: int = Field(primary_key=True)\n    owner: int = Field(\n        foreign_key='users.id')\n"},
			"item(id! owner->users) users(id! boss->users)"},
		"TypeORM": {map[string]string{"a.ts": "@Entity('users')\nexport class User { @PrimaryGeneratedColumn() id: number; @OneToMany(() => Post, p => p.author) posts: Post[]; }\n@Entity()\nexport class Post { @PrimaryColumn() id: number; @Column({ name: 'the_title' }) title: string; @ManyToOne(() => User, u => u.posts) @JoinColumn({ name: 'author_id' }) author: User; }"},
			"post(id! the_title author_id->users) users(id!)"},
		"Drizzle": {map[string]string{"a.ts": "export const users = pgTable('users', { id: serial('id').primaryKey() });\nexport const posts = pgTable('posts', { id: serial('id').primaryKey(), by: integer('author_id').references(() => users.id) });"},
			"posts(id! author_id->users) users(id!)"},
		"Mongoose": {map[string]string{"a.js": "const s = new Schema({ title: String, author: { type: ObjectId, ref: 'User' } });\nmodel('Post', s);\nconst u = new mongoose.Schema({ name: String }); mongoose.model('User', u);"},
			"posts(title author->users) users(name)"},
		"JPA": {map[string]string{"A.java": "@Entity\n@Table(name = \"orders\")\npublic class Order {\n @Id @GeneratedValue private Long id;\n private static final int X = 1;\n @ManyToOne @JoinColumn(name = \"buyer\") private Person buyer;\n @OneToMany(mappedBy = \"o\") private List<Line> lines;\n public Long getId() { return id; }\n}",
			"P.kt": "@Entity\nclass Person(@Id val id: Long, var fullName: String)"}, "orders(id! buyer->person) person(id! full_name)"},
		"Entity Framework": {map[string]string{"Db.cs": "public class Db : DbContext { public DbSet<Order> Orders { get; set; } public DbSet<Person> People { get; set; } }",
			"Order.cs": "public class Order : Thing { public Person Buyer { get; set; } public int BuyerId { get; set; } }\npublic class Thing { public int Id { get; set; } }\npublic class Person { public int Id { get; set; } public List<Order> Orders { get; set; } }"}, "Orders(Id! BuyerId->People) People(Id!)"},
		"GORM": {map[string]string{"a.go": "type User struct {\r\n\tgorm.Model\r\n\tName string\r\n}\r\ntype Post struct {\r\n\tID uint `gorm:\"primaryKey\"`\r\n\tAuthor users.User\r\n\tAuthorID uint\r\n\tTags []Tag `gorm:\"many2many:post_tags\"`\r\n}\ntype Tag struct {\n\tgorm.Model\n}"},
			"posts(id! author_id->users post_tags->tags*) tags(id!) users(id! name)"},
		"Diesel": {map[string]string{"s.rs": "diesel::table! {\n users (id) {\n id -> Int4,\n }\n}\ndiesel::table! {\n posts (id) {\n id -> Int4,\n #[max_length = 9]\n by -> Nullable<Int4>,\n }\n}\ndiesel::joinable!(posts -> users (by));"},
			"posts(id! by->users) users(id!)"},
		"Exposed": {map[string]string{"T.kt": "object Users : LongIdTable(\"users\") {\n val name = varchar(\"name\", 9)\n}\nobject Posts : Table() {\n val by = long(\"by\").references(Users.id)\n}"},
			"Posts(by->users) users(id! name)"},
		"only a name, and it could be two": {map[string]string{"a.sql": "CREATE TABLE users (id int); CREATE TABLE file (id int); CREATE TABLE files (id int); CREATE TABLE x (user_id int, file_id int, note_id int, note_type text);"},
			"file(id) files(id) users(id) x(user_id~>users file_id note_id note_type)"},
		"a column called like the key of another table": {map[string]string{"a.sql": "CREATE TABLE menus (idmenu int PRIMARY KEY); CREATE TABLE a (idx int PRIMARY KEY); CREATE TABLE b (idx int PRIMARY KEY); CREATE TABLE eventos (idevento int PRIMARY KEY, idmenu int, idx int, identity int);"},
			"a(idx!) b(idx!) eventos(idevento! idmenu~>menus idx identity) menus(idmenu!)"},
		"no tables": {map[string]string{"a.go": "package a"}, ""},
	} {
		root := fstest.MapFS{}
		for p, s := range x.files {
			root[p] = &fstest.MapFile{Data: []byte(s)}
		}
		if g := said(Read(root)); g != x.want {
			t.Errorf("%s:\n got %s\nwant %s", name, g, x.want)
		}
	}
}
