@core @pages
Feature: Pages and content blocks

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner writes a page from blocks and visitors read it
    When the owner saves the page "Giới thiệu" as "published" with the blocks:
      | type      | level | text                    | items             | ordered | label   | url      |
      | heading   | 2     | Về chúng tôi            |                   |         |         |          |
      | paragraph |       | Chúng tôi bán gạo sạch. |                   |         |         |          |
      | list      |       |                         | Gạo ST25; Gạo lứt | no      |         |          |
      | quote     |       | Ăn sạch để sống khỏe.   |                   |         |         |          |
      | button    |       |                         |                   |         | Liên hệ | /lien-he |
    Then a visitor sees "/gioi-thieu" with status 200 containing "Chúng tôi bán gạo sạch."
    And a visitor sees "/gioi-thieu" with status 200 containing "<li>Gạo lứt</li>"
    And a visitor sees "/gioi-thieu" with status 200 containing "Liên hệ</a>"

  Scenario: A Vietnamese title makes a readable address
    When the owner saves the page "Liên hệ" as "published" with the blocks:
      | type      | level | text              |
      | paragraph |       | Gọi 0905 123 456. |
    Then a visitor sees "/lien-he" with status 200 containing "Gọi 0905 123 456."

  Scenario: Text is shown as text, never as markup
    When the owner saves the page "An toàn" as "published" with the blocks:
      | type      | level | text                               |
      | paragraph |       | <script>alert(1)</script> xin chào |
    Then a visitor sees "/an-toan" with status 200 containing "&lt;script&gt;alert(1)&lt;/script&gt; xin chào"
    And a visitor does not see "<script>alert(1)" on "/an-toan"

  Scenario: A link that runs a script is refused
    When the owner tries to save the page "Liên kết xấu" as "published" with the blocks:
      | type   | label | url                 |
      | button | Bấm   | javascript:alert(1) |
    Then the response status is 422
    And the editor shows "Enter a web address that starts with https://"
    And a visitor opens "/lien-ket-xau"
    And the response status is 404

  Scenario: A draft stays hidden until it is published
    When the owner saves the page "Bản nháp" as "draft" with the blocks:
      | type      | level | text          |
      | paragraph |       | Chưa xong đâu |
    Then a visitor opens "/ban-nhap"
    And the response status is 404

  Scenario: An address that belongs to the system is refused
    When the owner tries to save the page "Quản trị" at the address "admin" with the blocks:
      | type      | level | text       |
      | paragraph |       | Trang quản |
    Then the response status is 422
    And the editor shows "This address belongs to the system."

  Scenario: A title that is a system word gets a number after it
    When the owner saves the page "Admin" as "published" with the blocks:
      | type      | level | text     |
      | paragraph |       | Xin chào |
    Then a visitor sees "/admin-2" with status 200 containing "Xin chào"

  Scenario: A heading without text is refused and the editor says why
    When the owner tries to save the page "Trống" as "published" with the blocks:
      | type    | level | text |
      | heading | 2     |      |
    Then the response status is 422
    And the editor shows "Block 1: Fill in every required field."

  Scenario: A photo that is not in the library is refused
    When the owner tries to save the page "Ảnh lạ" as "published" with the blocks:
      | type  | media | alt | caption |
      | image | 999   | Lúa |         |
    Then the response status is 422
    And the editor shows "Choose a photo from the library."

  Scenario: A photo needs a description for people who cannot see it
    When I upload a 1200x900 photo
    And the owner tries to save the page "Ảnh không chú thích" as "published" with the blocks:
      | type  | media  | alt | caption |
      | image | latest |     |         |
    Then the response status is 422
    And the editor shows "Describe the photo"

  Scenario: A photo is shown at 800 pixels wide, keeping its proportions
    When I upload a 1200x900 photo
    And the owner saves the page "Ảnh gạo" as "published" with the blocks:
      | type  | media  | alt     | caption     |
      | image | latest | Hạt gạo | Mùa vụ 2026 |
    Then a visitor sees the photo on "/anh-gao" at 800x600
    And a visitor sees "/anh-gao" with status 200 containing "Mùa vụ 2026"

  Scenario: A page without blocks shows its title only
    When the owner saves an empty page "Trang trống" as "published"
    Then a visitor sees "/trang-trong" with status 200 containing "Trang trống"

  Scenario: Pages have a Markdown version and appear in the sitemap
    When the owner saves the page "Giới thiệu" as "published" with the blocks:
      | type    | level | text         | items             | ordered |
      | heading | 2     | Về chúng tôi |                   |         |
      | list    |       |              | Gạo ST25; Gạo lứt | yes     |
    Then a visitor sees "/gioi-thieu.md" with status 200 containing "## Về chúng tôi"
    And a visitor sees "/gioi-thieu.md" with status 200 containing "1. Gạo ST25"
    And GET "/sitemap.xml" returns 200 containing "/gioi-thieu"

  Scenario: An editor writes a page and cannot open the users
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    And the editor saves the page "Liên hệ" as "published" with the blocks:
      | type      | level | text              |
      | paragraph |       | Gọi 0905 123 456. |
    Then a visitor sees "/lien-he" with status 200 containing "Gọi 0905 123 456."
    And the editor opens "/admin/users" and gets 403

  Scenario: Adding a block keeps the text already written
    When the owner adds a "quote" block to a page titled "Đang viết"
    Then the response status is 200
    And the editor shows "Đang viết"
